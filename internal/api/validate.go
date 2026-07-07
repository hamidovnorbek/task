package api

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/hamidovnorbek/task/internal/models"
)

const (
	nameMin = 3
	nameMax = 100
)

// phoneRe enforces the Uzbek MSISDN format: +998 followed by exactly 9 digits.
var phoneRe = regexp.MustCompile(`^\+998\d{9}$`)

// Validate checks a create request. All problems are collected into a single
// error so the client sees everything wrong at once.
func (r CreateDriverRequest) Validate() error {
	var errs []string
	errs = appendErr(errs, validateFullName(r.FullName))
	errs = appendErr(errs, validatePhone(r.Phone))
	errs = appendErr(errs, validateRequired("license_number", r.LicenseNumber))
	errs = appendErr(errs, validateRequired("car_model", r.CarModel))
	errs = appendErr(errs, validateRequired("car_plate", r.CarPlate))
	if r.Status != "" {
		errs = appendErr(errs, validateStatus(r.Status))
	}
	return join(errs)
}

// Validate checks a partial update: at least one field must be present, and
// every present field must itself be valid.
func (r UpdateDriverRequest) Validate() error {
	if r.FullName == nil && r.Phone == nil && r.LicenseNumber == nil &&
		r.CarModel == nil && r.CarPlate == nil {
		return errors.New("at least one field must be provided")
	}

	var errs []string
	if r.FullName != nil {
		errs = appendErr(errs, validateFullName(*r.FullName))
	}
	if r.Phone != nil {
		errs = appendErr(errs, validatePhone(*r.Phone))
	}
	if r.LicenseNumber != nil {
		errs = appendErr(errs, validateRequired("license_number", *r.LicenseNumber))
	}
	if r.CarModel != nil {
		errs = appendErr(errs, validateRequired("car_model", *r.CarModel))
	}
	if r.CarPlate != nil {
		errs = appendErr(errs, validateRequired("car_plate", *r.CarPlate))
	}
	return join(errs)
}

// Validate checks a status change request.
func (r UpdateStatusRequest) Validate() error {
	if strings.TrimSpace(r.Status) == "" {
		return errors.New("status is required")
	}
	return validateStatus(r.Status)
}

// Validate checks the list query parameters. Page/Limit are normalised later;
// only the optional status filter needs validating here.
func (p ListParams) Validate() error {
	if p.Status != "" {
		return validateStatus(p.Status)
	}
	return nil
}

// --- field validators ---

func validateFullName(s string) error {
	n := utf8.RuneCountInString(strings.TrimSpace(s))
	if n < nameMin || n > nameMax {
		return fmt.Errorf("full_name must be between %d and %d characters", nameMin, nameMax)
	}
	return nil
}

func validatePhone(s string) error {
	if !phoneRe.MatchString(s) {
		return errors.New("phone must be in the format +998XXXXXXXXX")
	}
	return nil
}

func validateRequired(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", field)
	}
	return nil
}

func validateStatus(s string) error {
	if !models.Status(s).IsValid() {
		return errors.New("status must be one of: active, inactive, blocked")
	}
	return nil
}

// --- error aggregation helpers ---

func appendErr(errs []string, err error) []string {
	if err != nil {
		return append(errs, err.Error())
	}
	return errs
}

func join(errs []string) error {
	if len(errs) == 0 {
		return nil
	}
	return errors.New(strings.Join(errs, "; "))
}
