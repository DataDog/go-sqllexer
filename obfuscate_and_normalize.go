// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

// ObfuscateAndNormalize takes an input SQL string and returns an normalized SQL string with metadata
// This function is a convenience function that combines the Obfuscator and Normalizer in one pass
func ObfuscateAndNormalize(input string, obfuscator *Obfuscator, normalizer *Normalizer, lexerOpts ...lexerOption) (normalizedSQL string, statementMetadata *StatementMetadata, err error) {
	var ec extractContext
	var predicate isPredicateContext
	lexer := New(input, lexerOpts...)
	keepISPredicate := obfuscator.config.KeepISPredicate && lexer.config.DBMS == DBMSPostgres
	obfuscate := func(token *Token, lastValueToken *LastValueToken) {
		if !keepISPredicate || !predicate.keep(token) {
			obfuscator.ObfuscateTokenValue(token, lastValueToken, lexerOpts...)
		}
		ec.maybeReplaceExtractField(token)
		ec.update(token)
	}
	return normalizer.normalize(lexer, obfuscate, lexerOpts...)
}
