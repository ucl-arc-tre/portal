package openapi

func (a GetAssetsParams) Valid() bool {
	return (a.Expiry == nil || a.Expiry.Valid()) && (a.Sort == nil || a.Sort.Valid())
}
