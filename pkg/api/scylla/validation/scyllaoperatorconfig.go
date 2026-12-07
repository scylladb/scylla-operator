// Copyright (c) 2023 ScyllaDB.

package validation

import (
	"fmt"
	"strings"

	"github.com/blang/semver/v4"
	imgreference "github.com/containers/image/v5/docker/reference"
	scyllav1alpha1 "github.com/scylladb/scylla-operator/pkg/api/scylla/v1alpha1"
	apimachineryvalidation "k8s.io/apimachinery/pkg/api/validation"
	apimachineryutilsets "k8s.io/apimachinery/pkg/util/sets"
	apimachineryutilvalidation "k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apimachinery/pkg/util/validation/field"
)

func ValidateImageRef(imageRef string, fldPath *field.Path) field.ErrorList {
	var allErrs field.ErrorList

	if len(imageRef) == 0 {
		allErrs = append(allErrs, field.Required(fldPath, "image reference can't be empty"))
	} else {
		_, err := imgreference.Parse(imageRef)
		if err != nil {
			allErrs = append(allErrs, field.Invalid(fldPath, imageRef, fmt.Sprintf("unable to parse image: %v", err)))
		}
	}

	return allErrs
}

func ValidateSemanticVersion(v string, fldPath *field.Path) field.ErrorList {
	var allErrs field.ErrorList

	if len(v) == 0 {
		allErrs = append(allErrs, field.Required(fldPath, "version can't be empty"))
	} else if len(strings.TrimSpace(v)) == 0 {
		allErrs = append(allErrs, field.Invalid(fldPath, v, "version contains only spaces"))
	} else {
		_, err := semver.ParseTolerant(v)
		if err != nil {
			allErrs = append(allErrs, field.Invalid(fldPath, v, fmt.Sprintf("unable to parse version: %v", err)))
		}
	}

	return allErrs
}

func ValidateScyllaOperatorConfig(nc *scyllav1alpha1.ScyllaOperatorConfig) field.ErrorList {
	return ValidateScyllaOperatorConfigSpec(&nc.Spec, field.NewPath("spec"))
}

func ValidateScyllaOperatorConfigSpec(spec *scyllav1alpha1.ScyllaOperatorConfigSpec, fldPath *field.Path) field.ErrorList {
	var allErrs field.ErrorList

	if spec.UnsupportedBashToolsImageOverride != nil {
		allErrs = append(allErrs, ValidateImageRef(*spec.UnsupportedBashToolsImageOverride, fldPath.Child("unsupportedBashToolsImageOverride"))...)
	}

	if spec.UnsupportedGrafanaImageOverride != nil {
		allErrs = append(allErrs, ValidateImageRef(*spec.UnsupportedGrafanaImageOverride, fldPath.Child("unsupportedGrafanaImageOverride"))...)
	}

	if spec.UnsupportedPrometheusVersionOverride != nil {
		allErrs = append(allErrs, ValidateSemanticVersion(*spec.UnsupportedPrometheusVersionOverride, fldPath.Child("unsupportedPrometheusVersionOverride"))...)
	}

	if spec.ConfiguredClusterDomain != nil {
		allErrs = append(allErrs, apimachineryutilvalidation.IsFullyQualifiedDomainName(fldPath.Child("configuredClusterDomain"), *spec.ConfiguredClusterDomain)...)
		for _, msg := range apimachineryutilvalidation.IsValidLabelValue(*spec.ConfiguredClusterDomain) {
			allErrs = append(allErrs, field.Invalid(fldPath.Child("configuredClusterDomain"), *spec.ConfiguredClusterDomain, msg))
		}
	}

	allErrs = append(allErrs, validateImagePullSecrets(spec.NodeTuningImagePullSecrets, fldPath.Child("nodeTuningImagePullSecrets"))...)

	return allErrs
}

func validateImagePullSecrets(imagePullSecrets []scyllav1alpha1.LocalObjectReference, fldPath *field.Path) field.ErrorList {
	var allErrs field.ErrorList

	names := apimachineryutilsets.New[string]()
	for i, s := range imagePullSecrets {
		if len(s.Name) == 0 {
			allErrs = append(allErrs, field.Required(fldPath.Index(i).Child("name"), ""))
			continue
		}

		for _, msg := range apimachineryvalidation.NameIsDNSSubdomain(s.Name, false) {
			allErrs = append(allErrs, field.Invalid(fldPath.Index(i).Child("name"), s.Name, msg))
		}

		if names.Has(s.Name) {
			allErrs = append(allErrs, field.Duplicate(fldPath.Index(i).Child("name"), s.Name))
		}
		names.Insert(s.Name)
	}

	return allErrs
}

func ValidateScyllaOperatorConfigUpdate(new, old *scyllav1alpha1.ScyllaOperatorConfig) field.ErrorList {
	allErrs := ValidateScyllaOperatorConfig(new)

	return allErrs
}

func GetWarningsOnScyllaOperatorConfigCreate(soc *scyllav1alpha1.ScyllaOperatorConfig) []string {
	return nil
}

func GetWarningsOnScyllaOperatorConfigUpdate(new, old *scyllav1alpha1.ScyllaOperatorConfig) []string {
	return nil
}
