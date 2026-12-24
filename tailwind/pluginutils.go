package tailwind

// Port of tailwindcss src/util/pluginUtils.js.

import (
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

func isArbitraryValue(s string) bool {
	return strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]")
}

func resolveArbitraryValue(modifier string, validate func(string) bool) (any, bool) {
	if !isArbitraryValue(modifier) {
		return nil, false
	}
	v := modifier[1 : len(modifier)-1]
	if !validate(v) {
		return nil, false
	}
	return normalize(v, ""), true
}

func lookupValue(values *Obj, key string) (any, bool) {
	if values == nil {
		return nil, false
	}
	v, ok := values.Get(key)
	if !ok || v == nil {
		return nil, false
	}
	return v, true
}

func asNegativeValue(modifier string, values *Obj, validate func(string) bool) (any, bool) {
	if pv, ok := lookupValue(values, modifier); ok {
		s, ok := negateValue(pv)
		return s, ok
	}
	if isArbitraryValue(modifier) {
		r, ok := resolveArbitraryValue(modifier, validate)
		if !ok {
			return nil, false
		}
		s, ok := negateValue(r)
		return s, ok
	}
	return nil, false
}

func alwaysValid(string) bool { return true }

func asValue(modifier string, opts *UtilOptions, validate func(string) bool) (any, bool) {
	if validate == nil {
		validate = alwaysValid
	}
	if v, ok := lookupValue(opts.values, modifier); ok {
		return v, true
	}
	if opts.supportsNegativeValues && strings.HasPrefix(modifier, "-") {
		return asNegativeValue(modifier[1:], opts.values, validate)
	}
	return resolveArbitraryValue(modifier, validate)
}

func splitUtilityModifier(modifier string) (string, string, bool) {
	slashIdx := strings.LastIndex(modifier, "/")
	arbStart := -1
	if slashIdx >= 0 {
		arbStart = strings.LastIndex(modifier[:slashIdx+1], "[")
	} else {
		arbStart = strings.LastIndex(modifier, "[")
		// JS lastIndexOf('[', -1) searches from index 0 only
		if arbStart > 0 {
			arbStart = -1
			if strings.HasPrefix(modifier, "[") {
				arbStart = 0
			}
		}
	}
	arbEnd := -1
	from := slashIdx
	if from < 0 {
		from = 0
	}
	if i := strings.Index(modifier[from:], "]"); i >= 0 {
		arbEnd = from + i
	}
	isNext := (slashIdx > 0 && modifier[slashIdx-1] == ']') || (slashIdx >= 0 && slashIdx+1 < len(modifier) && modifier[slashIdx+1] == '[')
	if !isNext {
		if arbStart != -1 && arbEnd != -1 && arbStart < slashIdx && slashIdx < arbEnd {
			if arbStart >= 0 {
				slashIdx = strings.LastIndex(modifier[:arbStart+1], "/")
			}
		}
	}
	if slashIdx == -1 || slashIdx == len(modifier)-1 {
		return modifier, "", false
	}
	if isArbitraryValue(modifier) && !strings.Contains(modifier, "]/[") {
		return modifier, "", false
	}
	return modifier[:slashIdx], modifier[slashIdx+1:], true
}

func asColor(modifier string, opts *UtilOptions, cfg *Config) (any, bool) {
	if v, ok := lookupValue(opts.values, modifier); ok {
		return parseColorFormat(v), true
	}
	color, alpha, hasAlpha := splitUtilityModifier(modifier)
	if hasAlpha {
		var normalized any
		if v, ok := lookupValue(opts.values, color); ok {
			normalized = v
		} else if isArbitraryValue(color) {
			normalized = color[1 : len(color)-1]
		} else {
			return nil, false
		}
		normalized = parseColorFormat(normalized)
		if isArbitraryValue(alpha) {
			v := withAlphaValue(normalized, normalize(alpha[1:len(alpha)-1], ""), nil)
			return v, v != nil
		}
		op, ok := lookupPath(cfg.Theme, []string{"opacity", alpha})
		if !ok || op == nil {
			return nil, false
		}
		v := withAlphaValue(normalized, op, nil)
		return v, v != nil
	}
	return asValue(modifier, opts, isColor)
}

func asLookupValue(modifier string, opts *UtilOptions) (any, bool) {
	return lookupValue(opts.values, modifier)
}

var typeValidators = map[string]func(string) bool{
	"url":           isURL,
	"image":         isImage,
	"length":        isLength,
	"percentage":    isPercentage,
	"position":      isPosition,
	"generic-name":  isGenericName,
	"family-name":   isFamilyName,
	"number":        isNumber,
	"line-width":    isLineWidth,
	"absolute-size": isAbsoluteSize,
	"relative-size": isRelativeSize,
	"shadow":        isShadow,
	"size":          isBackgroundSize,
}

var supportedTypes = map[string]bool{"any": true, "color": true, "url": true, "image": true, "length": true,
	"percentage": true, "position": true, "lookup": true, "generic-name": true, "family-name": true,
	"number": true, "line-width": true, "absolute-size": true, "relative-size": true, "shadow": true, "size": true}

func typeMap(typ, modifier string, opts *UtilOptions, cfg *Config) (any, bool) {
	switch typ {
	case "any":
		return asValue(modifier, opts, nil)
	case "color":
		return asColor(modifier, opts, cfg)
	case "lookup":
		return asLookupValue(modifier, opts)
	}
	if v, ok := typeValidators[typ]; ok {
		return asValue(modifier, opts, v)
	}
	return nil, false
}

var explicitTypeRe = lazyregexp.New(`^[\w-_]+$`)

// coerceValue returns (value, type, utilityModifier, ok).
func coerceValue(types []TypeSpec, modifier string, opts *UtilOptions, cfg *Config) (any, string, any, bool) {
	if opts.values != nil && opts.values.Has(modifier) {
		for _, t := range types {
			if r, ok := typeMap(t.Type, modifier, opts, cfg); ok && r != nil {
				return r, t.Type, nil, true
			}
		}
	}
	if isArbitraryValue(modifier) {
		arb := modifier[1 : len(modifier)-1]
		if i := strings.IndexByte(arb, ':'); i >= 0 {
			explicit, value := arb[:i], arb[i+1:]
			if explicitTypeRe.MatchString(explicit) {
				if !supportedTypes[explicit] {
					return nil, "", nil, false
				}
				if len(value) > 0 {
					v, ok := asValue("["+value+"]", opts, nil)
					return v, explicit, nil, ok
				}
			}
		}
	}
	for _, m := range getMatchingTypes(types, modifier, opts, cfg) {
		return m.value, m.typ, m.modifier, true
	}
	return nil, "", nil, false
}

// modifiers returns v, the modifiers that a utility can have, as MatchOptions
// takes them.
func modifiers(v any) any {
	switch v.(type) {
	case string, *Obj:
		return v
	case []any:
		return objOf(v)
	}
	return nil
}

type typeMatch struct {
	value    any
	typ      string
	modifier any
}

func getMatchingTypes(types []TypeSpec, rawModifier string, opts *UtilOptions, cfg *Config) []typeMatch {
	modifiersEnabled := cfg.flagEnabled("generalizedModifiers")
	modifier, utilMod, hasUtilMod := splitUtilityModifier(rawModifier)
	canUse := false
	if modifiersEnabled && opts.modifiers != nil {
		if s, ok := opts.modifiers.(string); ok && s == "any" {
			canUse = true
		} else if o, _ := opts.modifiers.(*Obj); o != nil {
			if (hasUtilMod && isArbitraryValue(utilMod)) || (hasUtilMod && o.Has(utilMod)) {
				canUse = true
			}
			if !hasUtilMod && o.Has("undefined") {
				canUse = true
			}
		}
	}
	if !canUse {
		modifier = rawModifier
		hasUtilMod = false
		utilMod = ""
	}
	if hasUtilMod && modifier == "" {
		modifier = "DEFAULT"
	}
	var utilModifier any
	if hasUtilMod {
		utilModifier = utilMod
		if o, ok := opts.modifiers.(*Obj); ok {
			if cv, ok := o.Get(utilMod); ok && cv != nil {
				utilModifier = cv
			} else if isArbitraryValue(utilMod) {
				utilModifier = normalize(utilMod[1:len(utilMod)-1], "")
			}
		}
	}
	var out []typeMatch
	for _, t := range types {
		if r, ok := typeMap(t.Type, modifier, opts, cfg); ok && r != nil {
			out = append(out, typeMatch{r, t.Type, utilModifier})
		}
	}
	return out
}
