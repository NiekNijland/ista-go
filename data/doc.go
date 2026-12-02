// Package data holds the typed values returned by the Ista portal.
//
// Every type offers a FromValue constructor (hydration from the decoded portal JSON, with PHP
// style casting so missing or oddly typed fields fall back to defaults) and a ToValue method (the
// same JSON shape, used for caching). The types also implement json.Marshaler and
// json.Unmarshaler through that representation.
package data
