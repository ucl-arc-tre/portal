package openapi

func (c GetContractsParams) Valid() bool {
	return c.Expiry == nil || c.Expiry.Valid()
}
