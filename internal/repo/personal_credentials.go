package repo

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

var ErrPersonalCredentialConflict = errors.New("个人凭据已变更，请刷新后重试")
var ErrPersonalCredentialStorage = errors.New("无法读取或保存个人凭据，请检查平台密钥与数据库")

type personalCredentialRow struct {
	UserID     int64  `gorm:"primaryKey;autoIncrement:false"`
	Name       string `gorm:"primaryKey;size:48"`
	Version    string `gorm:"size:64;not null"`
	Fields     []byte `gorm:"type:json;not null"`
	Scopes     []byte `gorm:"type:json;not null"`
	Ciphertext []byte `gorm:"type:mediumblob;not null"`
}

func (personalCredentialRow) TableName() string { return "personal_credentials" }

// PersonalCredential never includes secret values, even on write responses.
type PersonalCredential struct {
	Name    string   `json:"name"`
	Version string   `json:"version"`
	Fields  []string `json:"fields"`
	Scopes  []string `json:"scopes"`
}

type PersonalCredentialInput struct {
	Name    string             `json:"name"`
	Version string             `json:"version"`
	Fields  map[string]*string `json:"fields"` // null retains an existing value
	Scopes  []string           `json:"scopes"`
}

func (row personalCredentialRow) metadata() (PersonalCredential, error) {
	item := PersonalCredential{Name: row.Name, Version: row.Version}
	if json.Unmarshal(row.Fields, &item.Fields) != nil || json.Unmarshal(row.Scopes, &item.Scopes) != nil {
		return PersonalCredential{}, ErrPersonalCredentialStorage
	}
	return item, nil
}

func (item PersonalCredential) associatedData(userID int64) []byte {
	return mustJSON([]any{"personal_credentials", userID, item})
}

func (row personalCredentialRow) open(box cipher.AEAD) (map[string]string, error) {
	item, err := row.metadata()
	if err != nil {
		return nil, err
	}
	data, err := box.Open(nil, nil, row.Ciphertext, item.associatedData(row.UserID))
	if err != nil {
		return nil, ErrPersonalCredentialStorage
	}
	defer clear(data)
	var values map[string]string
	if json.Unmarshal(data, &values) != nil {
		return nil, ErrPersonalCredentialStorage
	}
	return values, nil
}

func (r *UsersRepo) PersonalCredentials(ctx context.Context, userID int64) ([]PersonalCredential, error) {
	var rows []personalCredentialRow
	if err := r.DB.WithContext(ctx).Omit("ciphertext").Where("user_id = ?", userID).Order("name").Find(&rows).Error; err != nil {
		return nil, ErrPersonalCredentialStorage
	}
	items := make([]PersonalCredential, 0, len(rows))
	for _, row := range rows {
		item, err := row.metadata()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (r *UsersRepo) SavePersonalCredential(ctx context.Context, userID int64, input PersonalCredentialInput) (PersonalCredential, error) {
	if userID <= 0 || !domain.ValidPersonalCredentialGroup(input.Name) || len(input.Fields) < 1 || len(input.Fields) > 16 || len(input.Scopes) > 128 {
		return PersonalCredential{}, fmt.Errorf("请使用有效的凭据组名，填写 1 到 16 个字段，最多授权 128 个 LOOP")
	}
	box, err := projectCredentialCipher()
	if err != nil {
		return PersonalCredential{}, err
	}
	item := PersonalCredential{Name: input.Name, Version: rand.Text(), Scopes: input.Scopes}
	values := make(map[string]string, len(input.Fields))
	size := 0
	var previous map[string]string
	for name, value := range input.Fields {
		if !domain.ValidPersonalCredentialField(name) {
			return PersonalCredential{}, fmt.Errorf("个人凭据字段名无效")
		}
		if value != nil {
			values[name] = *value
		} else {
			if input.Version == "" {
				return PersonalCredential{}, fmt.Errorf("请填写新字段的值")
			}
			if previous == nil {
				var old personalCredentialRow
				if err := r.DB.WithContext(ctx).Where("user_id = ? AND name = ? AND version = ?", userID, input.Name, input.Version).Take(&old).Error; err != nil {
					return PersonalCredential{}, ErrPersonalCredentialConflict
				}
				previous, err = old.open(box)
				if err != nil {
					return PersonalCredential{}, err
				}
			}
			values[name] = previous[name]
		}
		if strings.TrimSpace(values[name]) == "" || strings.ContainsRune(values[name], 0) {
			return PersonalCredential{}, fmt.Errorf("请填写有效的个人凭据值")
		}
		size += len(name) + len(values[name]) + 2
		if size > domain.ProjectCredentialEnvLimit {
			return PersonalCredential{}, fmt.Errorf("凭据变量合计不能超过 64 KiB")
		}
		item.Fields = append(item.Fields, name)
	}
	slices.Sort(item.Fields)
	slices.Sort(item.Scopes)
	item.Scopes = slices.Compact(item.Scopes)
	plaintext := mustJSON(values)
	defer clear(plaintext)
	row := personalCredentialRow{UserID: userID, Name: item.Name, Version: item.Version, Fields: mustJSON(item.Fields), Scopes: mustJSON(item.Scopes),
		Ciphertext: box.Seal(nil, nil, plaintext, item.associatedData(userID))}
	// A versioned update cannot overwrite a concurrent rotation or undo a revocation.
	db := r.DB.WithContext(ctx)
	var res *gorm.DB
	if input.Version == "" {
		res = db.Create(&row)
	} else {
		res = db.Model(&row).Where("version = ?", input.Version).Select("version", "fields", "scopes", "ciphertext").Updates(&row)
	}
	if errors.Is(res.Error, gorm.ErrDuplicatedKey) || (res.Error == nil && res.RowsAffected != 1) {
		return PersonalCredential{}, ErrPersonalCredentialConflict
	}
	if res.Error != nil {
		return PersonalCredential{}, ErrPersonalCredentialStorage
	}
	return item, nil
}

func (r *UsersRepo) DeletePersonalCredential(ctx context.Context, userID int64, name, version string) error {
	res := r.DB.WithContext(ctx).Where("user_id = ? AND name = ? AND version = ?", userID, name, version).Delete(&personalCredentialRow{})
	if res.Error != nil {
		return ErrPersonalCredentialStorage
	}
	if res.RowsAffected != 1 {
		return ErrPersonalCredentialConflict
	}
	return nil
}

// Resolve only the requested groups and fields. This deliberately does not
// populate RunCredentials.Extra, which can also be used outside the LOOP.
func (r *UsersRepo) ResolvePersonalCredentialEnv(ctx context.Context, userID int64, wf domain.WorkflowDefinition) (map[string]string, error) {
	if len(wf.PersonalCredentialEnv) == 0 {
		return nil, nil
	}
	if err := wf.ValidatePersonalCredentials(nil); err != nil {
		return nil, err
	}
	box, err := projectCredentialCipher()
	if err != nil {
		return nil, err
	}
	groups := make([]string, 0, len(wf.PersonalCredentialEnv))
	for _, binding := range wf.PersonalCredentialEnv {
		groups = append(groups, binding.Group)
	}
	var rows []personalCredentialRow
	if err := r.DB.WithContext(ctx).Where("user_id = ? AND name IN ?", userID, groups).Find(&rows).Error; err != nil {
		return nil, ErrPersonalCredentialStorage
	}
	scope := wf.PersonalCredentialScope()
	allowed := make(map[string]map[string]string)
	for _, row := range rows {
		item, err := row.metadata()
		if err != nil {
			return nil, err
		}
		if !slices.Contains(item.Scopes, scope) {
			continue
		}
		allowed[row.Name], err = row.open(box)
		if err != nil {
			return nil, err
		}
	}
	env := make(map[string]string, len(wf.PersonalCredentialEnv))
	for _, binding := range wf.PersonalCredentialEnv {
		value := allowed[binding.Group][binding.Field]
		if value == "" {
			return nil, fmt.Errorf("请运行责任人在「凭据管理 → 个人凭据」中填写 %s.%s 并授权当前 LOOP 版本", binding.Group, binding.Field)
		}
		env[binding.Variable] = value
	}
	return env, nil
}
