// loopforge-account explicitly provisions a local account. It never runs on
// service startup. Read the password from stdin so it does not enter argv.
//
// -disable and -enable 停用 / 启用 an existing account instead, with the same
// effect as 平台管理 → 成员账号: a disabled account cannot sign in and its
// sessions and API tokens stop working at once; no data is removed. They read
// no password.
package main

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
)

func main() {
	login := flag.String("user", "", "account login")
	admin := flag.Bool("admin", false, "grant platform administration")
	disable := flag.Bool("disable", false, "停用 the existing account: it can no longer sign in and its sessions end")
	enable := flag.Bool("enable", false, "启用 a disabled account again")
	flag.Parse()
	if *login == "" || len(*login) > 64 || strings.ContainsAny(*login, " \t\r\n") {
		log.Fatal("a login of 1–64 characters without spaces is required")
	}
	if *disable || *enable {
		if *disable && *enable || *admin {
			log.Fatal("use either -disable or -enable, without -admin")
		}
		s, err := repo.Open("")
		if err != nil {
			log.Fatal(err)
		}
		defer s.Close()
		msg, err := setDisabled(s, *login, *disable)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(msg)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 74))
	if err != nil {
		log.Fatal(err)
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	if len(password) < repo.MinPasswordLength || len(password) > repo.MaxPasswordLength {
		log.Fatalf("password must contain %d–%d bytes on stdin", repo.MinPasswordLength, repo.MaxPasswordLength)
	}
	s, err := repo.Open("")
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	if err := s.PutUser(domain.User{LoginName: *login, ChineseName: *login}); err != nil {
		log.Fatal(err)
	}
	u, ok := s.UserByLoginName(*login)
	if !ok {
		log.Fatal("could not read account")
	}
	if err := s.SetLocalPassword(u.ID, password); err != nil {
		log.Fatal(err)
	}
	if *admin {
		if err := s.SetUserPlatformRole(u.ID, domain.PlatformRoleAdmin); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Printf("Account %s is ready.\n", *login)
}

// setDisabled 停用 or 启用 an existing account; it never creates one.
func setDisabled(s *repo.Store, login string, disabled bool) (string, error) {
	u, ok := s.UserByLoginName(login)
	if !ok {
		return "", fmt.Errorf("account %s does not exist", login)
	}
	u, err := s.SetUserDisabled(u.ID, disabled, "loopforge-account")
	if err != nil {
		return "", err
	}
	if u.Disabled() {
		return fmt.Sprintf("Account %s is disabled; it can no longer sign in.", login), nil
	}
	return fmt.Sprintf("Account %s is enabled.", login), nil
}
