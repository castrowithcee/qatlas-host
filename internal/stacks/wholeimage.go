package stacks

import (
	"fmt"
	"regexp"
)

// wholeVar matches an image reference that is one variable with a default: ${VAR:-name:tag} or ${VAR-name:tag}.
var wholeVar = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*)(:?)-([^}$]*)\}$`)

// wholeImageVar turns an image reference that is a variable as a whole, with a default that has a tag, into a
// version variable: the repository comes from the default, the version is the tag of the value from .env, else
// of the default. A value in .env of another repository, or without a tag, gives a finding and no variable. ok is
// false when ref has another shape.
func wholeImageVar(img rawImage, env map[string]string) (vars []ImageVar, found []Finding, ok bool) {
	m := wholeVar.FindStringSubmatch(img.ref)
	if m == nil {
		return nil, nil, false
	}
	name, op, dflt := m[1], m[2], m[3]
	repo, tag, hasTag, digest := splitImage(dflt)
	if !hasTag || digest != "" || tag == "" {
		return nil, nil, false
	}
	iv := ImageVar{Service: img.service, Image: repo, Var: name, Value: tag, Source: SourceDefault, Whole: true, Default: tag}
	v, set := env[name]
	if !set || v == "" && op == ":" {
		return []ImageVar{iv}, floatingFinding(iv), true
	}
	vRepo, vTag, vHasTag, vDigest := splitImage(v)
	if vRepo != repo || !vHasTag || vDigest != "" || vTag == "" {
		return nil, []Finding{{Service: img.service, Kind: FindingDefaultImage, Image: v,
			Detail: fmt.Sprintf("variable %s must hold %s with a tag, like its default, so it is not updated", name, repo)}}, true
	}
	iv.Value, iv.Source = vTag, SourceEnv
	return []ImageVar{iv}, floatingFinding(iv), true
}

// floatingFinding reports a version variable whose value is a floating tag.
func floatingFinding(iv ImageVar) []Finding {
	if !floatingTags[iv.Value] {
		return nil
	}
	return []Finding{{Service: iv.Service, Kind: FindingFloatingTag, Image: iv.Image,
		Detail: fmt.Sprintf("variable %s holds the floating value %q", iv.Var, iv.Value)}}
}

// noTagImages resolves an image reference without a tag: a variable that holds the whole image gives a version
// variable, anything else a finding.
func noTagImages(img rawImage, repo string, env map[string]string) ([]ImageVar, []Finding) {
	if vars, found, ok := wholeImageVar(img, env); ok {
		return vars, found
	}
	return nil, []Finding{noTagFinding(img, repo, env)}
}
