package domain

import (
	neturl "net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Find review links in the order they are cited. We validate their host and
// project below before treating any link in free text as delivery evidence.
var hostedReviewURL = regexp.MustCompile(`https?://([^/\s"'<>#]+)/([^\s"'<>#]+)/(pull|merge_requests)/(\d+)`)

var githubPRLink = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/pull/\d+/?$`)

// IsGitHubPRURL reports whether text is exactly one GitHub pull request link.
func IsGitHubPRURL(text string) bool {
	return githubPRLink.MatchString(strings.TrimSpace(text))
}

// MR project keys of PRs/MRs on hosts other than github.com and the managed
// Gongfeng host: "ghe:<host>/<owner>/<repo>", "gitlab:<host>/<path>" and
// "gitea:<host>/<owner>/<repo>".
const (
	MRProjectGHE    = "ghe:"
	MRProjectGitLab = "gitlab:"
	MRProjectGitea  = "gitea:"
)

var (
	externalMRHost   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+(:[1-9][0-9]{0,4})?$`)
	externalPRPath   = regexp.MustCompile(`^/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/pull/([1-9][0-9]*)/?$`)
	externalMRPath   = regexp.MustCompile(`^/((?:[A-Za-z0-9_.-]+/)+[A-Za-z0-9_.-]+)/-/merge_requests/([1-9][0-9]*)/?$`)
	giteaPRPath      = regexp.MustCompile(`^/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/pulls/([1-9][0-9]*)/?$`)
	externalPathPart = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

func externalMRHostScope(host string) (string, bool) {
	if strings.HasPrefix(host, "[") {
		normalized, err := HTTPSHostScope("https://" + host)
		return normalized, err == nil
	}
	return host, host != "github.com" && externalMRHost.MatchString(host)
}

// ExternalMRProject splits a ghe:, gitlab: or gitea: MR project key into its
// platform, host and repository path.
func ExternalMRProject(project string) (platform, host, path string, ok bool) {
	rest := ""
	switch {
	case strings.HasPrefix(project, MRProjectGHE):
		platform, rest = GitPlatformGitHub, strings.TrimPrefix(project, MRProjectGHE)
	case strings.HasPrefix(project, MRProjectGitLab):
		platform, rest = GitPlatformGitLab, strings.TrimPrefix(project, MRProjectGitLab)
	case strings.HasPrefix(project, MRProjectGitea):
		platform, rest = GitPlatformGitea, strings.TrimPrefix(project, MRProjectGitea)
	default:
		return "", "", "", false
	}
	host, path, found := strings.Cut(rest, "/")
	host, validHost := externalMRHostScope(host)
	if !found || !validHost {
		return "", "", "", false
	}
	parts := strings.Split(path, "/")
	if len(parts) < 2 || (platform != GitPlatformGitLab && len(parts) != 2) {
		return "", "", "", false
	}
	for _, part := range parts {
		if !externalPathPart.MatchString(part) || part == "." || part == ".." {
			return "", "", "", false
		}
	}
	return platform, host, path, true
}

// GiteaMRProject is the "gitea:" MR project key of an HTTPS repository
// address (https://host/owner/repo[.git]) and its host, or ok=false when the
// address cannot name a Gitea repository.
func GiteaMRProject(cloneURL string) (project, host string, ok bool) {
	u, err := neturl.Parse(strings.TrimSpace(cloneURL))
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", "", false
	}
	host = strings.TrimSuffix(strings.ToLower(u.Host), ":443")
	path := strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git")
	project = MRProjectGitea + host + "/" + path
	if _, scope, _, valid := ExternalMRProject(project); valid {
		return project, scope, true
	}
	return "", "", false
}

// ParseDeliveryMRURL reads one stored PR/MR link: a github.com PR or managed
// Gongfeng MR as ParseGongfengMR does, a GitHub Enterprise PR
// (https://host/owner/repo/pull/N), a GitLab MR
// (https://host/group/repo/-/merge_requests/N) or a Gitea PR
// (https://host/owner/repo/pulls/N). Unlike ParseGongfengMRs it
// does not search free text, so a link merely quoted in an artifact never
// names an MR on another host.
func ParseDeliveryMRURL(text string) (project string, iid int, url string, ok bool) {
	if project, iid, url, ok = ParseGongfengMR(text); ok {
		return project, iid, url, true
	}
	u, err := neturl.Parse(strings.TrimSpace(text))
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawPath != "" {
		return "", 0, "", false
	}
	host, validHost := externalMRHostScope(strings.TrimSuffix(strings.ToLower(u.Host), ":443"))
	if !validHost {
		return "", 0, "", false
	}
	if match := externalPRPath.FindStringSubmatch(u.Path); match != nil {
		project = MRProjectGHE + host + "/" + match[1]
		iid, _ = strconv.Atoi(match[2])
	} else if match := externalMRPath.FindStringSubmatch(u.Path); match != nil {
		project = MRProjectGitLab + host + "/" + match[1]
		iid, _ = strconv.Atoi(match[2])
	} else if match := giteaPRPath.FindStringSubmatch(u.Path); match != nil {
		project = MRProjectGitea + host + "/" + match[1]
		iid, _ = strconv.Atoi(match[2])
	}
	if _, _, _, valid := ExternalMRProject(project); !valid || iid <= 0 {
		return "", 0, "", false
	}
	return project, iid, GongfengMRURL(project, iid), true
}

// GongfengMRRef is one merge request URL extracted from free text.
type GongfengMRRef struct {
	Project string
	IID     int
	URL     string
}

// ParseGongfengMR extracts the first Gongfeng merge request URL from text.
func ParseGongfengMR(text string) (project string, iid int, url string, ok bool) {
	refs := ParseGongfengMRs(text)
	if len(refs) == 0 {
		return "", 0, "", false
	}
	return refs[0].Project, refs[0].IID, refs[0].URL, true
}

// ParseGongfengMRs extracts unique Gongfeng merge request URLs in appearance order.
func ParseGongfengMRs(text string) []GongfengMRRef {
	var out []GongfengMRRef
	seen := map[string]struct{}{}
	for _, match := range hostedReviewURL.FindAllStringSubmatch(text, -1) {
		host, path, kind := match[1], match[2], match[3]
		var project string
		if kind == "pull" && strings.EqualFold(host, "github.com") && githubRepositoryPath.MatchString(path) {
			project = "github:" + path
		} else if kind == "merge_requests" && IsGongfengHost(host) {
			path = strings.TrimSuffix(strings.TrimSuffix(path, "/"), "/-")
			project = normalizeGongfengProjectPath(path)
			if project == "" && IsSafeGongfengProjectID(path) {
				project = path
			}
		}
		iid, _ := strconv.Atoi(match[4])
		if project == "" || iid <= 0 {
			continue
		}
		key := gongfengMRKey(project, iid)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, GongfengMRRef{Project: project, IID: iid, URL: GongfengMRURL(project, iid)})
	}
	return out
}

// MRArtifactPriority ranks run artifacts when recovering an issue's own MR.
// repository-patch / diffs score 0 because they quote other issues' MR URLs.
func MRArtifactPriority(name, path, nodeID string) int {
	n := strings.ToLower(strings.TrimSpace(name))
	p := strings.ToLower(strings.TrimSpace(path))
	blob := n + " " + p
	if strings.Contains(blob, "patch") || strings.Contains(blob, "diff") {
		return 0
	}
	switch n {
	case "mr-body":
		return 40
	case "closeout":
		return 30
	case "e2e-report":
		return 20
	}
	if strings.EqualFold(strings.TrimSpace(nodeID), "mr") {
		return 10
	}
	if strings.Contains(n, "mr") || strings.Contains(blob, "closeout") || strings.Contains(blob, "e2e-report") {
		return 10
	}
	return 0
}

// DeliveryMRList also accepts legacy analytics responses with one primary MR.
func (item AnalyticsDelivery) DeliveryMRList() []DeliveryMR {
	if len(item.MRs) > 0 {
		return item.MRs
	}
	if item.MRURL == "" {
		return nil
	}
	return []DeliveryMR{{Project: item.MRProject, IID: item.MRIID, URL: item.MRURL, State: item.MRState}}
}

func SummarizeDeliveries(items []AnalyticsDelivery) AnalyticsDeliverySummary {
	out := AnalyticsDeliverySummary{Issues: len(items)}
	mrs := map[string]string{}
	var durationSum, durationN int64
	var execSum, execN int64
	execValues := make([]int64, 0, len(items))
	for _, item := range items {
		if item.SOPSucceeded {
			out.SOPSucceeded++
			out.CompletedIssues++
		}
		// 按受控标签归类需求，同一需求只计一次（items 已按 Issue 聚合）。
		switch NormalizeMetricCategory(item.Category) {
		case MetricCategoryRequirement:
			out.RequirementCount++
		case MetricCategoryBugfix:
			out.BugFixCount++
		}
		if !item.CostKnown {
			out.CostUnknownIssues++
		}
		if item.ExecutionDurationMs > 0 {
			execSum += item.ExecutionDurationMs
			execN++
			execValues = append(execValues, item.ExecutionDurationMs)
		}
		list := item.DeliveryMRList()
		if len(list) > 0 {
			out.WithMR++
		}
		if item.DirectDelivery {
			out.DirectIssues++
			if len(list) > 0 {
				out.DirectWithMR++
			}
			if item.Delivered {
				out.DirectDelivered++
			}
		}
		if recordDeliveryMRs(mrs, list) {
			out.IssuesWithMergedMR++
		}
		if item.Delivered {
			out.Delivered++
		}
		out.TotalTokens += item.Tokens
		out.TotalCostUSD += item.CostUSD
		if item.DurationMs > 0 {
			durationSum += item.DurationMs
			durationN++
		}
	}
	out.TotalMRs = len(mrs)
	out.MRMerged, out.MRIntegrated = countDeliveryMRStates(mrs)
	if durationN > 0 {
		out.AverageDurationMs = durationSum / durationN
	}
	if execN > 0 {
		out.AverageExecutionDurationMs = execSum / execN
		out.P50ExecutionDurationMs = analyticsPercentile(execValues, 50)
		out.P95ExecutionDurationMs = analyticsPercentile(execValues, 95)
	}
	return out
}

// recordDeliveryMRs folds one issue's MRs into mrs, the deduplicated
// identity→best-state table, keeping the higher-ranked state for each MR. MRs
// without a recognizable identity are skipped. It reports whether any
// recorded MR of this issue is merged.
func recordDeliveryMRs(mrs map[string]string, list []DeliveryMR) bool {
	merged := false
	for _, mr := range list {
		key := analyticsMRKey(mr)
		if key == "" {
			continue
		}
		if state, ok := mrs[key]; !ok || AnalyticsMRRank(mr.State) > AnalyticsMRRank(state) {
			mrs[key] = mr.State
		}
		merged = merged || mr.State == "merged"
	}
	return merged
}

// countDeliveryMRStates counts the merged and integrated MRs in the
// deduplicated identity→state table built by recordDeliveryMRs.
func countDeliveryMRStates(mrs map[string]string) (merged, integrated int) {
	for _, state := range mrs {
		switch state {
		case "merged":
			merged++
		case "integrated":
			integrated++
		}
	}
	return merged, integrated
}

// gongfengMRKey is the case-insensitive identity of a Gongfeng MR.
func gongfengMRKey(project string, iid int) string {
	return strings.ToLower(project) + "#" + strconv.Itoa(iid)
}

// analyticsMRKey dedups one delivery MR across URL forms: a parseable URL wins
// over the stored project/iid, and the trimmed URL is the last resort.
func analyticsMRKey(mr DeliveryMR) string {
	project, iid := mr.Project, mr.IID
	if p, n, _, ok := ParseDeliveryMRURL(mr.URL); ok {
		project, iid = p, n
	}
	if project != "" && iid > 0 {
		return gongfengMRKey(project, iid)
	}
	return strings.TrimSpace(mr.URL)
}

// analyticsPercentile 取最近邻分位数，输入允许无序（内部排序副本）。
func analyticsPercentile(values []int64, pct int) int64 {
	if len(values) == 0 || pct <= 0 {
		return 0
	}
	sorted := make([]int64, len(values))
	copy(sorted, values)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	if pct >= 100 {
		return sorted[len(sorted)-1]
	}
	idx := (len(sorted) - 1) * pct / 100
	return sorted[idx]
}

// 受控统计标签：用于交付指标归类与前端筛选。
const (
	MetricCategoryRequirement = "requirement"
	MetricCategoryBugfix      = "bugfix"
	MetricCategoryOther       = "other"
)

// NormalizeMetricCategory 将受控标签归一到枚举值，空值归为 other。
func NormalizeMetricCategory(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "requirement", "需求开发", "feature", "需求":
		return MetricCategoryRequirement
	case "bugfix", "bug", "bug 修复", "bug修复", "缺陷修复":
		return MetricCategoryBugfix
	default:
		return MetricCategoryOther
	}
}

// FinalizeAnalyticsDelivery sets default MR state labels and delivered flag.
func FinalizeAnalyticsDelivery(item *AnalyticsDelivery) {
	if item.MRURL == "" && item.MRState == "" {
		item.MRState = "none"
	}
	if item.MRURL != "" && item.MRState == "" {
		item.MRState = "unknown"
	}
	item.Delivered = (item.SOPSucceeded || item.DirectDelivery) && item.MRState == "merged"
}

// NormalizeBranchName strips refs/heads/ and origin/ prefixes for comparison.
func NormalizeBranchName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(name, "refs/heads/")
	name = strings.TrimPrefix(name, "origin/")
	return strings.TrimSpace(name)
}

func SameGitBranch(a, b string) bool {
	left := NormalizeBranchName(a)
	right := NormalizeBranchName(b)
	return left != "" && strings.EqualFold(left, right)
}

// SameGongfengMR reports whether two free-text URLs refer to the same
// Gongfeng merge request (project + IID), ignoring /- vs non-/- URL forms.
func SameGongfengMR(a, b string) bool {
	pa, ia, _, oka := ParseDeliveryMRURL(a)
	pb, ib, _, okb := ParseDeliveryMRURL(b)
	if !oka || !okb {
		left, right := strings.TrimSpace(a), strings.TrimSpace(b)
		return left != "" && strings.EqualFold(left, right)
	}
	return ia == ib && strings.EqualFold(pa, pb)
}

// IsMainlineBranch reports whether target is the repository default branch.
// When defaultBranch is empty, main and master are both treated as mainline.
func IsMainlineBranch(target, defaultBranch string) bool {
	target = NormalizeBranchName(target)
	if target == "" {
		return false
	}
	if def := NormalizeBranchName(defaultBranch); def != "" {
		return SameGitBranch(target, def)
	}
	return SameGitBranch(target, "master") || SameGitBranch(target, "main")
}

// ClassifyMRDeliveryState maps Gongfeng merge state + target onto analytics states.
// "merged" means the change is on the repository default branch.
// A merge into the integrate baseline (or any other non-default branch) is "integrated".
// A Gongfeng merged MR with an empty target is "unknown" so we never claim 已合入.
func ClassifyMRDeliveryState(gongfengState, targetBranch, defaultBranch, integrateBranch string) string {
	state := strings.ToLower(strings.TrimSpace(gongfengState))
	if state != "merged" {
		if state == "" {
			return "unknown"
		}
		return state
	}
	if NormalizeBranchName(targetBranch) == "" {
		return "unknown"
	}
	if IsMainlineBranch(targetBranch, defaultBranch) {
		return "merged"
	}
	_ = integrateBranch
	return "integrated"
}

func AnalyticsMRRank(state string) int {
	switch state {
	case "merged":
		return 3
	case "integrated":
		return 2
	case "opened", "reopened", "closed":
		return 1
	default:
		return 0
	}
}

// BaselinePromoteIssueID marks a mr_delivery_states row as the
// integrate → default-branch MR. It is not a real work item.
const BaselinePromoteIssueID = "__baseline_promote__"

func IsBaselinePromoteIssueID(id string) bool {
	return strings.TrimSpace(id) == BaselinePromoteIssueID
}

// EffectiveAnalyticsMRState upgrades a work MR that only landed on the
// integrate baseline after the issue itself was marked mainline-merged
// (the human-owned baseline → default MR landed).
func EffectiveAnalyticsMRState(classified, issueDeliveryMRState string) string {
	if classified == "integrated" && strings.EqualFold(strings.TrimSpace(issueDeliveryMRState), "merged") {
		return "merged"
	}
	return classified
}

// KeepMainlineDeliveryLabel reports whether a looked-up work-MR state
// must not overwrite an already-promoted mainline label.
func KeepMainlineDeliveryLabel(current, lookedUp string) bool {
	if !strings.EqualFold(strings.TrimSpace(current), "merged") {
		return false
	}
	switch lookedUp {
	case "integrated", "unknown", "":
		return true
	default:
		return false
	}
}

// BranchListed reports whether branch appears in a commit's ref names.
func BranchListed(names []string, branch string) bool {
	if NormalizeBranchName(branch) == "" {
		return false
	}
	for _, name := range names {
		if SameGitBranch(name, branch) {
			return true
		}
	}
	return false
}

// WorkLandedWithPromote reports whether a baseline merge should be treated as
// already on the default branch after this promote MR merged. Delivery labels
// use commit containment instead; this remains for callers that only have times.
func WorkLandedWithPromote(workAt, promoteAt time.Time) bool {
	if workAt.IsZero() || promoteAt.IsZero() {
		return true
	}
	return !workAt.After(promoteAt)
}
