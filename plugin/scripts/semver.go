package main

import "strings"

// semver is a parsed module version such as v1.2.3, v1.2.3-pre.1 or
// v0.0.0-20240101000000-abcdef123456. Build metadata (+incompatible) is kept
// for printing but ignored when comparing, as the go command does.
type semver struct {
	major, minor, patch string
	pre                 string
}

func parseSemver(v string) (semver, bool) {
	var s semver
	if !strings.HasPrefix(v, "v") {
		return s, false
	}
	v = v[1:]
	if i := strings.IndexByte(v, '+'); i >= 0 {
		build := v[i+1:]
		if build == "" || !validIdents(build) {
			return s, false
		}
		v = v[:i]
	}
	if i := strings.IndexByte(v, '-'); i >= 0 {
		s.pre = v[i+1:]
		if s.pre == "" || !validIdents(s.pre) {
			return s, false
		}
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return s, false
	}
	for _, p := range parts {
		if !isNum(p) {
			return s, false
		}
	}
	s.major, s.minor, s.patch = parts[0], parts[1], parts[2]
	return s, true
}

func validIdents(s string) bool {
	for _, id := range strings.Split(s, ".") {
		if id == "" {
			return false
		}
		for _, c := range id {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-') {
				return false
			}
		}
	}
	return true
}

func isNum(s string) bool {
	if s == "" {
		return false
	}
	if len(s) > 1 && s[0] == '0' {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func cmpNum(a, b string) int {
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// compareVersions orders two valid versions as semver does. Callers check
// validity first; an invalid version sorts below every valid one.
func compareVersions(a, b string) int {
	x, okx := parseSemver(a)
	y, oky := parseSemver(b)
	switch {
	case !okx && !oky:
		return strings.Compare(a, b)
	case !okx:
		return -1
	case !oky:
		return 1
	}
	if c := cmpNum(x.major, y.major); c != 0 {
		return c
	}
	if c := cmpNum(x.minor, y.minor); c != 0 {
		return c
	}
	if c := cmpNum(x.patch, y.patch); c != 0 {
		return c
	}
	return comparePre(x.pre, y.pre)
}

func comparePre(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		an, bn := isNum(as[i]), isNum(bs[i])
		switch {
		case an && bn:
			return cmpNum(as[i], bs[i])
		case an:
			return -1
		case bn:
			return 1
		default:
			return strings.Compare(as[i], bs[i])
		}
	}
	switch {
	case len(as) < len(bs):
		return -1
	case len(as) > len(bs):
		return 1
	}
	return 0
}
