package openapi

func (c GetContractsParams) Valid() bool {
	return (c.Expiry == nil || c.Expiry.Valid()) && (c.Sort == nil || c.Sort.Valid())
}
