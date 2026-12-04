// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package queryengine

import (
	"regexp"
	"slices"
)

// formulaArithmetic is what a formula on a restricted connection may have
// besides its references to measures.
var formulaArithmetic = regexp.MustCompile(`^[0-9\s.+\-*/()]*$`)

// checkRestrictedDataset checks a dataset on a restricted connection: its
// table is listed, every field is a listed column, joins are column to
// column, and formulas only do arithmetic on measures. Anything else could
// read what the connection does not allow.
func checkRestrictedDataset(dataset Dataset, checked checkedModels) []ModelError {
	allowedTables, restricted := checked.restricted[dataset.ConnectionID]
	if !restricted {
		return nil
	}

	columns, tableAllowed := allowedTables[dataset.Table]
	if !tableAllowed {
		modelError := ModelError{Code: ErrorTableNotAllowed, Source: dataset.Name, Field: dataset.Table}

		return []ModelError{modelError}
	}

	var modelErrors []ModelError

	for _, dimension := range dataset.Dimensions {
		code, allowed := checkAllowedColumn(dimension.SQL, columns)
		if !allowed {
			modelError := ModelError{Code: code, Source: dataset.Name, Field: dimension.Name}
			modelErrors = append(modelErrors, modelError)
		}
	}

	for _, measure := range dataset.Measures {
		code, allowed := checkAllowedMeasure(measure, columns)
		if !allowed {
			modelError := ModelError{Code: code, Source: dataset.Name, Field: measure.Name}
			modelErrors = append(modelErrors, modelError)
		}
	}

	for _, join := range dataset.Joins {
		code, allowed := checkAllowedJoin(join, columns, checked)
		if !allowed {
			modelError := ModelError{Code: code, Source: dataset.Name, Field: join.OtherDataset}
			modelErrors = append(modelErrors, modelError)
		}
	}

	return modelErrors
}

func checkAllowedColumn(fieldSQL string, columns []string) (ErrorCode, bool) {
	if !isPlainName(fieldSQL) {
		return ErrorSQLNotAllowed, false
	}

	if !slices.Contains(columns, fieldSQL) {
		return ErrorColumnNotAllowed, false
	}

	return "", true
}

func checkAllowedMeasure(measure Measure, columns []string) (ErrorCode, bool) {
	if measure.Type == MeasureFormula {
		if !isArithmeticFormula(measure.SQL) {
			return ErrorSQLNotAllowed, false
		}

		return "", true
	}

	countsRows := measure.Type == MeasureCount && measure.SQL == ""
	if countsRows {
		return "", true
	}

	return checkAllowedColumn(measure.SQL, columns)
}

// checkAllowedJoin allows only "this column = other column", both listed. A
// join to a dataset on another connection is left to the query, which
// refuses to mix connections.
func checkAllowedJoin(join Join, columns []string, checked checkedModels) (ErrorCode, bool) {
	if join.CustomCondition != "" {
		return ErrorSQLNotAllowed, false
	}

	code, allowed := checkAllowedColumn(join.Column, columns)
	if !allowed {
		return code, false
	}

	other, found := checked.datasetsByName[join.OtherDataset]
	if !found {
		return "", true
	}

	otherTables, otherRestricted := checked.restricted[other.ConnectionID]
	if !otherRestricted {
		return "", true
	}

	return checkAllowedColumn(join.OtherColumn, otherTables[other.Table])
}

// isArithmeticFormula says whether a formula only adds, takes away,
// multiplies and divides other measures and numbers. {DATASET} is not
// allowed: it would let the formula write its own SQL over the table.
func isArithmeticFormula(formula string) bool {
	withoutReferences := measureReference.ReplaceAllStringFunc(formula, func(reference string) string {
		if reference == "{"+ownDatasetReference+"}" {
			return reference
		}

		return "1"
	})

	return formulaArithmetic.MatchString(withoutReferences)
}
