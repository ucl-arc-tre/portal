package openapi

func (a GetAssetsParams) Valid() bool {
	return a.Expiry == nil || a.Expiry.Valid()
}
