package handlers

// must unwraps a store read; a database that does not answer ends the test run.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
