package main

import (
	"bytes"
	"cmp"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Packages that send mail, or make the HTML for it.
var mailPackage = regexp.MustCompile(`^(net/smtp|gopkg\.in/(gomail|mail)\.v2|github\.com/((go-gomail|Shopify)/gomail|go-mail/mail|wneessen/go-mail|xhit/go-simple-mail|jordan-wright/email|domodwyer/mailyak|emersion/go-smtp|resend(labs)?/resend-go|sendgrid/sendgrid-go|mailgun/mailgun-go|mailjet/mailjet-apiv3-go|mailersend/mailersend-go|getbrevo/brevo-go|(keighl|mrz1836)/postmark|matcornic/hermes|vanng822/go-premailer|aws/aws-sdk-go(-v2)?/service/ses(v2)?))(/|$)`)

var (
	mailName   = regexp.MustCompile(`(?i)mail|notif|newsletter`)
	markupFile = regexp.MustCompile(`(?i)\.(html?|templ|g?o?tmpl|gohtml|tpl|go|mjml|[jt]sx)$`)
	mailMarkup = regexp.MustCompile(`(?i)<(html|table|body|div|p)[ >]`)
	webPage    = regexp.MustCompile(`hx-|<button|<form|<input|<script|x-data|data-on`)
	inline     = regexp.MustCompile(`style=\\?["']`)
	classLists = regexp.MustCompile(`class="([^"]{1,400})"`)
	// Names that say that the classes are Tailwind's
	tailwindName = regexp.MustCompile(`^((sm|md|lg|dark|hover):)?(-?[mp][xytblr]?-\d+|text-(xs|sm|base|lg|\d?xl|gray-\d+|white|center)|bg-[a-z]+-\d+|font-(bold|medium|semibold)|rounded(-\w+)?|flex|grid|w-full|max-w-\w+)$`)
)

// emails counts how the projects of some folders style the mails that they
// send. The folders are those of fetch. It takes a file for a mail if its path
// says mail, notification or newsletter and it has HTML, but nothing that only
// a page in a browser has.
func emails(roots []string) error {
	projects, send, templates := 0, 0, 0
	packages, kinds := map[string]int{}, map[string]int{}
	for _, root := range roots {
		dirs, err := os.ReadDir(filepath.Join(root, "p"))
		if err != nil {
			return err
		}
		for _, dir := range dirs {
			projects++
			used, kind, err := mailsOf(filepath.Join(root, "p", dir.Name()))
			if err != nil {
				return err
			}
			if len(used) == 0 {
				continue
			}
			send++
			for name := range used {
				packages[name]++
			}
			if len(kind) > 0 {
				templates++
			}
			for k, file := range kind {
				kinds[k]++
				if k == mailTailwind {
					fmt.Printf("%s: %s in %s\n", dir.Name(), k, file)
				}
			}
		}
	}
	fmt.Printf("\n%d projects, %d send mail, %d of them have HTML for it\n", projects, send, templates)
	for _, k := range slices.SortedFunc(maps.Keys(kinds), func(a, b string) int { return kinds[b] - kinds[a] }) {
		fmt.Printf("%6d  %s\n", kinds[k], k)
	}
	fmt.Println("packages:")
	for _, name := range slices.SortedFunc(maps.Keys(packages), func(a, b string) int {
		return cmp.Or(packages[b]-packages[a], strings.Compare(a, b))
	}) {
		fmt.Printf("%6d  %s\n", packages[name], name)
	}
	return nil
}

// How a mail can be styled.
const (
	mailTailwind = "names of Tailwind's classes"
	mailInline   = "style attributes"
	mailElement  = "a style element"
	mailPlain    = "no styles, or none in that file"
)

// mailsOf returns the packages for mail that a project imports, and a file for
// each way in which its mails are styled.
func mailsOf(dir string) (used map[string]bool, kinds map[string]string, err error) {
	used, kinds = map[string]bool{}, map[string]string{}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains([]string{"node_modules", ".git", "vendor", "testdata", "dist", "build"}, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		name, _ := filepath.Rel(dir, path)
		if !d.Type().IsRegular() || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		text, err := readUpTo(path, 1<<20)
		if err != nil || text == nil {
			return err
		}
		if strings.HasSuffix(name, ".go") {
			if file, err := parser.ParseFile(token.NewFileSet(), "", text, parser.ImportsOnly); err == nil {
				for _, spec := range file.Imports {
					if p, _ := strconv.Unquote(spec.Path.Value); mailPackage.MatchString(p) {
						used[mailPackage.FindStringSubmatch(p)[1]] = true
					}
				}
			}
		}
		if !mailName.MatchString(name) || !markupFile.MatchString(name) || strings.HasSuffix(name, "_templ.go") ||
			!mailMarkup.Match(text) || webPage.Match(text) {
			return nil
		}
		names := 0
		for _, m := range classLists.FindAllSubmatch(text, -1) {
			for class := range bytes.FieldsSeq(m[1]) {
				if tailwindName.Match(class) {
					names++
				}
			}
		}
		kind := mailPlain
		switch {
		case names >= 5:
			kind = mailTailwind
		case len(inline.FindAll(text, 3)) == 3:
			kind = mailInline
		case bytes.Contains(text, []byte("<style")):
			kind = mailElement
		}
		if kinds[kind] == "" {
			kinds[kind] = filepath.ToSlash(name)
		}
		return nil
	})
	return used, kinds, err
}

// readUpTo returns the text of a file, or nil if it is larger than size.
func readUpTo(path string, size int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil || info.Size() > size {
		return nil, err
	}
	return os.ReadFile(path)
}
