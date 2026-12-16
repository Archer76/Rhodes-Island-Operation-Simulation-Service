package workspace

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// CompleteDir 对输入路径做单层目录补全：
//   - 空输入补为默认目录并带分隔符；
//   - 唯一匹配直接补全（目录带分隔符）；
//   - 多个匹配补到大小写不敏感的最长公共前缀，并返回候选列表。
func CompleteDir(text, base string) (string, []string) {
	raw := strings.TrimSpace(text)
	sep := string(os.PathSeparator)
	if strings.Contains(raw, "/") && !strings.Contains(raw, "\\") {
		sep = "/"
	}
	if raw == "" {
		root := base
		if root == "" {
			root = DefaultConfigStore().DefaultGuidesDir()
		}
		return root + sep, nil
	}

	var head, tail string
	if strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, "\\") {
		head, tail = raw, ""
	} else {
		head, tail = filepath.Split(raw)
	}

	probe := ExpandUser(head)
	if probe == "" {
		probe = "."
	}
	st, err := os.Stat(probe)
	if err != nil || !st.IsDir() {
		return raw, nil
	}
	ents, err := os.ReadDir(probe)
	if err != nil {
		return raw, nil
	}
	names := make([]string, 0, len(ents))
	lowTail := strings.ToLower(tail)
	for _, e := range ents {
		n := e.Name()
		if !strings.HasPrefix(strings.ToLower(n), lowTail) {
			continue
		}
		if e.IsDir() {
			n += sep
		}
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return raw, nil
	}
	if len(names) == 1 {
		return head + names[0], nil
	}
	low := commonPrefixFold(names)
	r, lr := []rune(names[0]), []rune(low)
	if len(lr) > len(r) {
		lr = r
	}
	return head + string(r[:len(lr)]), names
}

func commonPrefixFold(names []string) string {
	if len(names) == 0 {
		return ""
	}
	prefix := []rune(strings.ToLower(names[0]))
	for _, n := range names[1:] {
		cur := []rune(strings.ToLower(n))
		i := 0
		for i < len(prefix) && i < len(cur) && prefix[i] == cur[i] {
			i++
		}
		prefix = prefix[:i]
		if len(prefix) == 0 {
			break
		}
	}
	return string(prefix)
}

// ExpandUser 展开 ~ 与 ~/（含 ~\）。
func ExpandUser(p string) string {
	if p == "" || p[0] != '~' {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~\\") {
		return filepath.Join(home, p[2:])
	}
	return p
}
