package wrapper_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/lang/go/dddcheck/wrapper"
)

const loadingPrelude = `package user

import (
	"os"
	"errors"
	"fmt"
	"slices"

	"example.test/app/core/domain/other"
)

var errInvalid = errors.New("invalid")

type User struct {
	raw string
	id  string
}

func NewUser(raw, id string) (User, error) {
	if raw == "" {
		return User{}, errInvalid
	}
	return User{raw: raw, id: id}, nil
}

func build(raw, id string) (User, error) {
	if raw == "" {
		return User{}, errInvalid
	}
	return User{raw: raw, id: id}, nil
}

func buildLegacy(raw, id string) (User, error) {
	if raw == "x" {
		return User{}, errInvalid
	}
	return User{raw: raw, id: id}, nil
}

func validateA(value string) error {
	if value == "" {
		return errInvalid
	}
	return nil
}

func validateB(value string) error {
	if value == "x" {
		return errInvalid
	}
	return nil
}

func validateAll(raw, id string) error {
	if id == "legacy" {
		return validateA(raw)
	}
	return validateB(raw)
}

func valid(value string) bool { return value != "" }

func parse(value string) (string, bool) { return value, value != "" }

func normalise(value string) (string, error) {
	if value == "" {
		return "", errInvalid
	}
	return value, nil
}

func must(value string, err error) string {
	if err != nil {
		panic(err)
	}
	return value
}

func (u *User) check() error {
	if u.raw == "" {
		return errInvalid
	}
	return nil
}

var _ = fmt.Sprint
var _ = slices.Contains[[]string]
var _ = other.NewName
`

type loaderForm struct {
	name     string
	loader   string
	findings int
}

func loaderForms() []loaderForm {
	return []loaderForm{
		{"plain if", `func ReconstituteUser(raw, id string) (User, error) {
	if raw == "" {
		return User{}, errInvalid
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"or of two fields", `func ReconstituteUser(raw, id string) (User, error) {
	if raw == "" || id == "" {
		return User{}, errInvalid
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"switch without tag", `func ReconstituteUser(raw, id string) (User, error) {
	switch {
	case raw == "":
		return User{}, errInvalid
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"switch on the value", `func ReconstituteUser(raw, id string) (User, error) {
	switch raw {
	case "":
		return User{}, errInvalid
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"helper with error", `func ReconstituteUser(raw, id string) (User, error) {
	if err := validateA(raw); err != nil {
		return User{}, err
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"errors.Join of helpers", `func ReconstituteUser(raw, id string) (User, error) {
	if err := errors.Join(validateA(raw), validateB(id)); err != nil {
		return User{}, err
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"return of a builder", `func ReconstituteUser(raw, id string) (User, error) {
	return build(raw, id)
}`, 0},
		{"return of a builder inside a branch", `func ReconstituteUser(raw, id string) (User, error) {
	if id == "legacy" {
		return buildLegacy(raw, id)
	} else {
		return build(raw, id)
	}
}`, 0},
		{"method on the object built", `func ReconstituteUser(raw, id string) (User, error) {
	stored := User{raw: raw, id: id}
	if err := stored.check(); err != nil {
		return User{}, err
	}
	return stored, nil
}`, 0},
		{"method through a pointer", `func ReconstituteUser(raw, id string) (User, error) {
	stored := &User{raw: raw, id: id}
	if err := stored.check(); err != nil {
		return User{}, err
	}
	return *stored, nil
}`, 0},
		{"helper that answers a bool", `func ReconstituteUser(raw, id string) (User, error) {
	if !valid(raw) {
		return User{}, errInvalid
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"helper that answers ok", `func ReconstituteUser(raw, id string) (User, error) {
	value, ok := parse(raw)
	if !ok {
		return User{}, errInvalid
	}
	return User{raw: value, id: id}, nil
}`, 0},
		{"must around a constructor", `func ReconstituteUser(raw, id string) (User, error) {
	value := must(normalise(raw))
	return User{raw: value, id: id}, nil
}`, 0},
		{"loop over a slice of conditions", `func ReconstituteUser(raw, id string) (User, error) {
	for _, broken := range []bool{raw == "", id == "x"} {
		if broken {
			return User{}, errInvalid
		}
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"loop over a map of conditions", `func ReconstituteUser(raw, id string) (User, error) {
	for name, broken := range map[string]bool{"raw": raw == ""} {
		if broken {
			return User{}, fmt.Errorf("%s", name)
		}
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"ContainsFunc with a closure", `func ReconstituteUser(raw, id string) (User, error) {
	if slices.ContainsFunc([]string{raw}, func(item string) bool { return item == "" }) {
		return User{}, errInvalid
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"constructor of another package", `func ReconstituteUser(raw, id string) (User, error) {
	value, err := other.NewName(raw)
	if err != nil {
		return User{}, err
	}
	return User{raw: value, id: id}, nil
}`, 0},
		{"calls the creator and sets the id", `func ReconstituteUser(raw, id string) (User, error) {
	created, err := NewUser(raw, "x")
	if err != nil {
		return User{}, err
	}
	created.id = id
	return created, nil
}`, 0},
		{"named error result with a bare return", `func ReconstituteUser(raw, id string) (user User, err error) {
	if raw == "" {
		err = errInvalid
		return
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"errors collected and joined in an if", `func ReconstituteUser(raw, id string) (User, error) {
	var errs []error
	if raw == "" {
		errs = append(errs, errInvalid)
	}
	if err := errors.Join(errs...); err != nil {
		return User{}, err
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"errors collected and joined in the return", `func ReconstituteUser(raw, id string) (User, error) {
	var errs []error
	if raw == "" {
		errs = append(errs, errInvalid)
	}
	return User{raw: raw, id: id}, errors.Join(errs...)
}`, 0},
		{"deferred check", `func ReconstituteUser(raw, id string) (user User, err error) {
	defer func() {
		if raw == "" {
			err = errInvalid
		}
	}()
	return User{raw: raw, id: id}, nil
}`, 0},
		{"flag turned off by a condition", `func ReconstituteUser(raw, id string) (User, error) {
	ok := true
	if raw == "" {
		ok = false
	}
	if !ok {
		return User{}, errInvalid
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"second validation replaces the first error", `func ReconstituteUser(raw, id string) (User, error) {
	err := validateA(raw)
	if err == nil {
		err = validateB(id)
	}
	if err != nil {
		return User{}, err
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"helper that returns the error of another in a branch", `func ReconstituteUser(raw, id string) (User, error) {
	if err := validateAll(raw, id); err != nil {
		return User{}, err
	}
	return User{raw: raw, id: id}, nil
}`, 0},
		{"no check at all", `func ReconstituteUser(raw, id string) (User, error) {
	return User{raw: raw, id: id}, nil
}`, 1},
		{"check of another field only", `func ReconstituteUser(raw, id string) (User, error) {
	if id == "" {
		return User{}, errInvalid
	}
	return User{raw: raw, id: id}, nil
}`, 1},
		{"error of the helper dropped", `func ReconstituteUser(raw, id string) (User, error) {
	validateA(raw)
	return User{raw: raw, id: id}, nil
}`, 1},
	}
}

func TestMainJudgesEveryUsualWayOfCheckingInALoader(t *testing.T) {
	for _, form := range loaderForms() {
		t.Run(form.name, func(t *testing.T) {
			root := inWorkspace(t)
			write(t, root, "arch.yml", "ddd:\n  domain: [\"core/domain/...\"]\n")
			write(t, root, "core/domain/user/user.go", loadingPrelude+"\n"+form.loader+"\n")
			out := filepath.Join(root, "report.sarif")

			code := wrapper.Main([]string{"--config", "arch.yml", "--module-prefix", "example.test/app", "--out", out, "core/domain/user/user.go"})

			require.Equal(t, 0, code)
			data := read(t, out)
			assert.Equal(t, form.findings, strings.Count(data, `"ruleId": "D23-loading-checks-less"`), data)
		})
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}
