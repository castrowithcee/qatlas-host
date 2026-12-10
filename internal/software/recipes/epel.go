package recipes

import (
	_ "embed"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The public keys that sign the packages of EPEL 9 and EPEL 10, as the Fedora project publishes them. Their
// fingerprints are FF8AD1344597106ECE813B918A3872BF3228467C (EPEL 9) and
// 7D8D15CBFC4E62688591FB2633D98517E37ED158 (EPEL 10); a test pins both.
var (
	//go:embed keys/epel-9.asc
	epel9Key string
	//go:embed keys/epel-10.asc
	epel10Key string
)

// epelStep sets up EPEL on a host of the RHEL family that has none. Tools that RHEL, Rocky Linux and AlmaLinux
// ship only there use it before their package step; on a host of apt it does nothing.
func epelStep() recipe.EPEL {
	return recipe.EPEL{Keys: map[string]string{"9": epel9Key, "10": epel10Key}}
}
