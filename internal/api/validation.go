package api

import (
	"regexp"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/rahulv017/expenditure-tracker/internal/api/gen"
)

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

func validateCategoryInput(input *gen.CategoryInput) []gen.FieldError {
	if input == nil {
		return []gen.FieldError{{Field: "body", Message: "is required"}}
	}
	var errs []gen.FieldError
	nameLength := utf8.RuneCountInString(input.Name)
	if nameLength < 1 || nameLength > 80 {
		errs = append(errs, gen.FieldError{Field: "name", Message: "must be between 1 and 80 characters"})
	}
	return errs
}

func validateExpenseInput(input *gen.ExpenseInput) []gen.FieldError {
	if input == nil {
		return []gen.FieldError{{Field: "body", Message: "is required"}}
	}
	var errs []gen.FieldError
	if input.AmountMinor <= 0 {
		errs = append(errs, gen.FieldError{Field: "amount_minor", Message: "must be greater than 0"})
	}
	if !currencyPattern.MatchString(input.Currency) {
		errs = append(errs, gen.FieldError{Field: "currency", Message: "must be three uppercase letters"})
	}
	if input.CategoryId == uuid.Nil {
		errs = append(errs, gen.FieldError{Field: "category_id", Message: "is required"})
	}
	if input.SpentOn.IsZero() {
		errs = append(errs, gen.FieldError{Field: "spent_on", Message: "is required"})
	}
	if input.Description != nil && utf8.RuneCountInString(*input.Description) > 500 {
		errs = append(errs, gen.FieldError{Field: "description", Message: "must be at most 500 characters"})
	}
	return errs
}

func pagination(limit, offset *int) (int, int, []gen.FieldError) {
	effectiveLimit := 50
	effectiveOffset := 0
	if limit != nil {
		effectiveLimit = *limit
	}
	if offset != nil {
		effectiveOffset = *offset
	}
	var errs []gen.FieldError
	if effectiveLimit < 1 || effectiveLimit > 200 {
		errs = append(errs, gen.FieldError{Field: "limit", Message: "must be between 1 and 200"})
	}
	if effectiveOffset < 0 {
		errs = append(errs, gen.FieldError{Field: "offset", Message: "must be 0 or greater"})
	}
	return effectiveLimit, effectiveOffset, errs
}
