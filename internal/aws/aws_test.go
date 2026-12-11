package aws

import (
	"errors"
	"testing"
)

func TestParseServers(t *testing.T) {
	s, err := parseServers(`[{"id":"i-1","state":"running","ip":"1.2.3.4","type":"m7i-flex.large","lifecycle":"spot"}]`)
	if err != nil || s.ID != "i-1" || s.Address() != "1.2.3.4:25565" || s.Lifecycle != "spot" {
		t.Errorf("got %+v, %v", s, err)
	}

	// 꺼진 인스턴스는 공인 IP 가 null 로 올 수 있다.
	s, err = parseServers(`[{"id":"i-1","state":"stopped","ip":null,"type":"m7i-flex.large","lifecycle":null}]`)
	if err != nil || s.Address() != "" {
		t.Errorf("got %+v, %v", s, err)
	}

	if _, err := parseServers(`[]`); !errors.Is(err, ErrNotDeployed) {
		t.Errorf("an empty list means not deployed, got %v", err)
	}
}

func TestQuote(t *testing.T) {
	cases := map[string]string{
		"list":      `'list'`,
		"say it's":  `'say it'\''s'`,
		"a; b $(c)": `'a; b $(c)'`,
	}
	for in, want := range cases {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEnvOverrides(t *testing.T) {
	t.Setenv("MC_REGION", " us-west-2 ")
	t.Setenv("MC_LOGIN_REGION", "")
	if Region() != "us-west-2" || LoginRegion() != "us-west-2" {
		t.Errorf("login follows the server region: region=%q login=%q", Region(), LoginRegion())
	}
	t.Setenv("MC_LOGIN_REGION", "ap-southeast-2")
	if LoginRegion() != "ap-southeast-2" {
		t.Errorf("login=%q", LoginRegion())
	}
}
