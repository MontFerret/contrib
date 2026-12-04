package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

func TestNewSmoke(t *testing.T) {
	module := New()
	if module == nil {
		t.Fatal("expected module to be non-nil")
	}
	if module.Name() != "db/redis" {
		t.Fatalf("expected module name %q, got %q", "db/redis", module.Name())
	}
}

func TestOpenValidationThroughFerret(t *testing.T) {
	t.Parallel()

	_, err := runFQL(t, `return db::redis::open({})`)
	assertErrorContains(t, err, "url is required")

	_, err = runFQL(t, `return db::redis::open({ url: "unix:///tmp/redis.sock" })`)
	assertErrorContains(t, err, "unsupported Redis URL scheme")
}

func TestCloseRejectsWrongHandleThroughFerret(t *testing.T) {
	t.Parallel()

	_, err := runFQL(t, `return db::redis::close("invalid")`)
	assertErrorContains(t, err, "expected Redis connection handle")
}

func TestIntegrationRedisThroughFerret(t *testing.T) {
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		t.Skip("REDIS_URL is not set")
	}

	id := fmt.Sprintf("ferret:redis:%d", time.Now().UnixNano())
	sessionKey := "session:" + id
	profileKey := "profile:" + id
	rolesKey := "roles:" + id
	listKey := "list:" + id
	counterKey := "counter:" + id
	missingKey := "missing:" + id
	mgetFirstKey := "mget:first:" + id
	mgetSecondKey := "mget:second:" + id
	quotedKey := "quoted:" + id

	t.Cleanup(func() {
		_, _ = runFQL(t, `
			let redis = db::redis::open({ url: @redisURL })
			let deleted = query one "DEL $keys..." in redis using redis_exec with {
				keys: [
					@sessionKey,
					@profileKey,
					@rolesKey,
					@listKey,
					@counterKey,
					@missingKey,
					@mgetFirstKey,
					@mgetSecondKey,
					@quotedKey
				]
			}
			return db::redis::close(redis)
		`,
			ferret.WithRuntimeParam("redisURL", runtime.NewString(redisURL)),
			ferret.WithRuntimeParam("sessionKey", runtime.NewString(sessionKey)),
			ferret.WithRuntimeParam("profileKey", runtime.NewString(profileKey)),
			ferret.WithRuntimeParam("rolesKey", runtime.NewString(rolesKey)),
			ferret.WithRuntimeParam("listKey", runtime.NewString(listKey)),
			ferret.WithRuntimeParam("counterKey", runtime.NewString(counterKey)),
			ferret.WithRuntimeParam("missingKey", runtime.NewString(missingKey)),
			ferret.WithRuntimeParam("mgetFirstKey", runtime.NewString(mgetFirstKey)),
			ferret.WithRuntimeParam("mgetSecondKey", runtime.NewString(mgetSecondKey)),
			ferret.WithRuntimeParam("quotedKey", runtime.NewString(quotedKey)),
		)
	})

	output, err := runFQL(t, `
		let redis = db::redis::open({ url: @redisURL })
		let set = query one "SET session:$id $value EX $ttl NX" in redis using redis_exec with {
			id: @id,
			value: "hello world",
			ttl: 60
		}
		let blockedSet = query one "SET session:$id $value EX $ttl NX" in redis using redis_exec with {
			id: @id,
			value: "Other",
			ttl: 60
		}
		let value = query one "GET session:$id" in redis using redis with {
			id: @id
		}
		let hset = query one "HSET profile:$id name $name age $age score $score active $active" in redis using redis_exec with {
			id: @id,
			name: "Tim",
			age: 42,
			score: 1.5,
			active: true
		}
		let profile = query one "HGETALL profile:$id" in redis using redis with {
			id: @id
		}
		let mset = query one "MSET $pairs..." in redis using redis_exec with {
			pairs: [@mgetFirstKey, "first", @mgetSecondKey, "second"]
		}
		let mget = query "MGET $keys..." in redis using redis with {
			keys: [@mgetFirstKey, @mgetSecondKey]
		}
		let quotedSet = query one 'SET $key "hello quoted world"' in redis using redis_exec with {
			key: @quotedKey
		}
		let quotedValue = query one "GET $key" in redis using redis with {
			key: @quotedKey
		}
		let sadd = query one "SADD roles:$id $roles..." in redis using redis_exec with {
			id: @id,
			roles: ["admin", "editor"]
		}
		let roleCount = query one "SCARD roles:$id" in redis using redis with {
			id: @id
		}
		let pushed = query one "RPUSH $key $items..." in redis using redis_exec with {
			key: @listKey,
			items: ["first", "second", "third"]
		}
		let items = query "LRANGE $key $start $stop" in redis using redis with {
			key: @listKey,
			start: 0,
			stop: -1
		}
		let firstIncrement = query one "INCR $key" in redis using redis_exec with {
			key: @counterKey
		}
		let secondIncrement = query one "INCR $key" in redis using redis_exec with {
			key: @counterKey
		}
		let missing = query one "GET missing:$id" in redis using redis with {
			id: @id
		}
		let deleted = query one "DEL $key" in redis using redis_exec with {
			key: @counterKey
		}
		let closed = db::redis::close(redis)
		return {
			set,
			blockedSet,
			value,
			hset,
			profile,
			mset,
			mget,
			quotedSet,
			quotedValue,
			sadd,
			roleCount,
			pushed,
			items,
			firstIncrement,
			secondIncrement,
			missing,
			deleted,
			closed
		}
	`,
		ferret.WithRuntimeParam("redisURL", runtime.NewString(redisURL)),
		ferret.WithRuntimeParam("id", runtime.NewString(id)),
		ferret.WithRuntimeParam("listKey", runtime.NewString(listKey)),
		ferret.WithRuntimeParam("counterKey", runtime.NewString(counterKey)),
		ferret.WithRuntimeParam("mgetFirstKey", runtime.NewString(mgetFirstKey)),
		ferret.WithRuntimeParam("mgetSecondKey", runtime.NewString(mgetSecondKey)),
		ferret.WithRuntimeParam("quotedKey", runtime.NewString(quotedKey)),
	)
	if err != nil {
		t.Fatalf("unexpected Redis integration error: %v", err)
	}
	assertIntegrationOutput(t, output)

	_, err = runFQL(t, `
		let redis = db::redis::open({ url: @redisURL })
		return query one "SET session:$id blocked" in redis using redis with {
			id: @id
		}
	`,
		ferret.WithRuntimeParam("redisURL", runtime.NewString(redisURL)),
		ferret.WithRuntimeParam("id", runtime.NewString(id)),
	)
	assertErrorContains(t, err, "is not marked read-only; use redis_exec")

	_, err = runFQL(t, `
		let redis = db::redis::open({ url: @redisURL })
		return query one "GET" in redis using redis
	`, ferret.WithRuntimeParam("redisURL", runtime.NewString(redisURL)))
	assertErrorContains(t, err, "wrong number of arguments")

	_, err = runFQL(t, `
		let redis = db::redis::open({ url: @redisURL })
		return query one "FERRET_UNKNOWN_COMMAND" in redis using redis_exec
	`, ferret.WithRuntimeParam("redisURL", runtime.NewString(redisURL)))
	assertErrorContains(t, err, "unknown command")

	_, err = runFQL(t, `
		let redis = db::redis::open({ url: @redisURL })
		return query one "BLPOP $key $seconds" in redis using redis_exec with {
			key: @missingKey,
			seconds: 1
		} options {
			timeout: "10ms"
		}
	`,
		ferret.WithRuntimeParam("redisURL", runtime.NewString(redisURL)),
		ferret.WithRuntimeParam("missingKey", runtime.NewString(missingKey)),
	)
	if err == nil {
		t.Fatal("expected blocking command to observe query timeout")
	}
}

func assertIntegrationOutput(t *testing.T, output *ferret.Content) {
	t.Helper()

	var actual struct {
		BlockedSet      any               `json:"blockedSet"`
		Missing         any               `json:"missing"`
		Profile         map[string]string `json:"profile"`
		Set             string            `json:"set"`
		Value           string            `json:"value"`
		MSet            string            `json:"mset"`
		MGet            []string          `json:"mget"`
		QuotedSet       string            `json:"quotedSet"`
		QuotedValue     string            `json:"quotedValue"`
		Items           []string          `json:"items"`
		HSet            int               `json:"hset"`
		SAdd            int               `json:"sadd"`
		RoleCount       int               `json:"roleCount"`
		Pushed          int               `json:"pushed"`
		FirstIncrement  int               `json:"firstIncrement"`
		SecondIncrement int               `json:"secondIncrement"`
		Deleted         int               `json:"deleted"`
		Closed          bool              `json:"closed"`
	}
	if err := json.Unmarshal(output.Data, &actual); err != nil {
		t.Fatalf("failed to decode Redis integration output: %v", err)
	}

	if actual.Set != "OK" || actual.BlockedSet != nil || actual.Value != "hello world" || actual.HSet != 4 ||
		actual.Profile["name"] != "Tim" || actual.Profile["age"] != "42" ||
		actual.Profile["score"] != "1.5" || actual.Profile["active"] != "1" ||
		actual.MSet != "OK" || !equalStrings(actual.MGet, []string{"first", "second"}) ||
		actual.QuotedSet != "OK" || actual.QuotedValue != "hello quoted world" ||
		actual.SAdd != 2 || actual.RoleCount != 2 ||
		actual.Pushed != 3 || !equalStrings(actual.Items, []string{"first", "second", "third"}) ||
		actual.FirstIncrement != 1 || actual.SecondIncrement != 2 || actual.Missing != nil ||
		actual.Deleted != 1 || !actual.Closed {
		t.Fatalf("unexpected Redis integration output: %#v", actual)
	}
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}

	return true
}

func runFQL(t *testing.T, query string, opts ...ferret.Option) (*ferret.Content, error) {
	t.Helper()

	engineOptions := append([]ferret.Option{ferret.WithModules(New())}, opts...)
	harness := sdktest.New(t, engineOptions...)

	return collectResult(harness.Run(context.Background(), query))
}

func assertErrorContains(t *testing.T, err error, expected string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected error containing %q", expected)
	}
	if !strings.Contains(err.Error(), expected) {
		t.Fatalf("expected error containing %q, got %q", expected, err.Error())
	}
}
