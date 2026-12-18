package recipes

import "fmt"

// CheckElsewhere refuses to propose the install of the recipe name to another host when this program knows the
// recipe and a proposal without settings cannot carry what it needs. It leaves out every rule that depends on the
// system of this host. The other host decides itself, so a recipe this program does not know passes.
func CheckElsewhere(name string) error {
	rec, ok := Default().Get(name)
	if !ok {
		return nil
	}
	if len(rec.MadeSecrets()) > 0 {
		return fmt.Errorf("%s cannot be proposed: its install makes a key in the vault of that host, which an administrator does there", name)
	}
	if _, err := rec.Check(nil); err != nil {
		return fmt.Errorf("%s cannot be proposed without its settings: %w", name, err)
	}
	if err := rec.RequireSecrets(nil); err != nil {
		return fmt.Errorf("%s cannot be proposed without its secret, which an administrator enters on that host: %w", name, err)
	}
	return nil
}
