package tfaddr

import (
	"fmt"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
)

type TFAddr struct {
	Type string
	Name string
}

func (res TFAddr) String() string {
	if res.Type == "" {
		return ""
	}
	return res.Type + "." + res.Name
}

// ValidIdentifier reports whether s is a valid HCL2/Terraform identifier.
func ValidIdentifier(s string) bool {
	return hclsyntax.ValidIdentifier(s)
}

// Validate checks that both the resource type and name are valid HCL2/Terraform identifiers.
func (res TFAddr) Validate() error {
	if !ValidIdentifier(res.Type) {
		return fmt.Errorf("invalid terraform resource type %q: must be a valid HCL identifier", res.Type)
	}
	if !ValidIdentifier(res.Name) {
		return fmt.Errorf("invalid terraform resource name %q: must be a valid HCL identifier", res.Name)
	}
	return nil
}

func ParseTFResourceAddr(v string) (*TFAddr, error) {
	segs := strings.Split(v, ".")
	if len(segs) != 2 || segs[0] == "" || segs[1] == "" {
		return nil, fmt.Errorf("malformed resource address: %s", v)
	}
	addr := &TFAddr{Type: segs[0], Name: segs[1]}
	if err := addr.Validate(); err != nil {
		return nil, fmt.Errorf("malformed resource address %q: %w", v, err)
	}
	return addr, nil
}
