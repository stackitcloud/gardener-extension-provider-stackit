// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Gardener contributors
//
// SPDX-License-Identifier: Apache-2.0

package openstack

import (
	"context"
	"fmt"
	"strings"

	extensionscontroller "github.com/gardener/gardener/extensions/pkg/controller"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Credentials contains the necessary OpenStack credential information.
type Credentials struct {
	DomainName string
	TenantName string

	// either authenticate with username/password credentials
	Username string
	Password string // #nosec: G117

	// or application credentials
	ApplicationCredentialID     string
	ApplicationCredentialName   string
	ApplicationCredentialSecret string

	AuthURL string
	CACert  string

	Insecure bool
}

// GetCredentials computes for a given context and infrastructure the corresponding credentials object.
func GetCredentials(ctx context.Context, c client.Client, secretRef corev1.SecretReference) (*Credentials, error) {
	secret, err := extensionscontroller.GetSecretByReference(ctx, c, &secretRef)
	if err != nil {
		return nil, err
	}
	return ExtractCredentials(secret)
}

// ExtractCredentials generates a credentials object for a given provider secret.
func ExtractCredentials(secret *corev1.Secret) (*Credentials, error) {
	if secret.Data == nil {
		return nil, fmt.Errorf("secret does not contain any data")
	}
	domainName, err := getRequired(secret, DomainName)
	if err != nil {
		return nil, err
	}
	tenantName, err := getRequired(secret, TenantName)
	if err != nil {
		return nil, err
	}
	userName := getOptional(secret, UserName)
	password := getOptional(secret, Password)
	applicationCredentialID := getOptional(secret, ApplicationCredentialID)
	applicationCredentialName := getOptional(secret, ApplicationCredentialName)
	applicationCredentialSecret := getOptional(secret, ApplicationCredentialSecret)
	authURL := getOptional(secret, AuthURL)
	caCert := getOptional(secret, CACert)

	err = ValidateSecrets(userName, password, applicationCredentialID, applicationCredentialName, applicationCredentialSecret)
	if err != nil {
		return nil, fmt.Errorf("%w in secret %s/%s", err, secret.Namespace, secret.Name)
	}

	return &Credentials{
		DomainName:                  domainName,
		TenantName:                  tenantName,
		Username:                    userName,
		Password:                    password,
		ApplicationCredentialID:     applicationCredentialID,
		ApplicationCredentialName:   applicationCredentialName,
		ApplicationCredentialSecret: applicationCredentialSecret,
		AuthURL:                     authURL,
		CACert:                      caCert,
		Insecure:                    strings.ToLower(strings.TrimSpace(string(secret.Data[Insecure]))) == "true",
	}, nil
}

// ValidateSecrets checks if either basic auth or application credentials are completely provided
func ValidateSecrets(userName, password, appID, appName, appSecret string) error {
	if password != "" {
		if appSecret != "" {
			return fmt.Errorf("cannot specify both '%s' and '%s'", Password, ApplicationCredentialSecret)
		}
		if userName == "" {
			return fmt.Errorf("'%s' is required if '%s' is given", UserName, Password)
		}
	} else {
		if appSecret == "" {
			return fmt.Errorf("must either specify '%s' or '%s'", Password, ApplicationCredentialSecret)
		}
		if appID == "" && (userName == "" || appName == "") {
			return fmt.Errorf("'%s' and '%s' are required if application credentials are used without '%s'",
				ApplicationCredentialName, UserName, ApplicationCredentialID)
		}
	}

	return nil
}

// getOptional returns optional value for a corresponding key or empty string
func getOptional(secret *corev1.Secret, key string) string {
	if value, ok := secret.Data[key]; ok {
		return string(value)
	}
	return ""
}

// getRequired checks if the provided map has a valid value for a corresponding key.
func getRequired(secret *corev1.Secret, key string) (string, error) {
	value, ok := secret.Data[key]
	if !ok {
		return "", fmt.Errorf("missing %q data key in secret %s/%s", key, secret.Namespace, secret.Name)
	}
	if len(value) == 0 {
		return "", fmt.Errorf("key %q in secret %s/%s cannot be empty", key, secret.Namespace, secret.Name)
	}
	return string(value), nil
}
