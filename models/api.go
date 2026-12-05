package models

type CreateShortLink struct {
	Url string
}

type CreateResponse struct {
	Code   string
	Status string
}

type ErrorResponse struct {
	Error  string
	Status string
}
