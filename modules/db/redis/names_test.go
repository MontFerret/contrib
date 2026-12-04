package redis

import "testing"

// TestFunctionNamesResolveCaseInsensitively pins the canonical lowercase
// spelling while keeping uppercase and mixed-case calls working. Reaching the
// handle validation proves the call resolved to the registered function.
func TestFunctionNamesResolveCaseInsensitively(t *testing.T) {
	t.Parallel()

	for _, query := range []string{
		`return db::redis::close("invalid")`,
		`RETURN DB::REDIS::CLOSE("invalid")`,
		`Return Db::Redis::Close("invalid")`,
	} {
		_, err := runFQL(t, query)
		assertErrorContains(t, err, "expected Redis connection handle")
	}
}
