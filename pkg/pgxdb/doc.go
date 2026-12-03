// Package pgxdb opens pgx pools for gocore consumers and runs row-level-security
// scoped transactions on them.
//
// NewPool parses the DSN, applies the given Options, attaches an otelpgx OTel
// tracer (always last, so an Option cannot remove it), and verifies
// connectivity with a Ping. If the ping fails the pool is closed before the
// error is returned, so callers never receive a broken pool.
//
// RLS (via NewRLS) wraps a pool for the fail-closed row-level-security
// pattern: InUserTx runs a function in a transaction with a session GUC
// ("app.current_user_id" by default, see WithGUC) set transaction-locally to the
// user ID, and rolls back on any error.
//
// # Boot connect retry
//
// NewPoolWithRetry is NewPool that survives Postgres or its network policy not
// being ready yet at boot. ConnectRetryFromEnv configures it per app through two
// environment variables, where <PREFIX> is the app name (for example BYGUL, next
// to BYGUL_PG_DSN):
//
//	<PREFIX>_PG_CONNECT_ATTEMPTS  positive integer, default 6
//	<PREFIX>_PG_CONNECT_BACKOFF   positive Go duration such as "1s", default 1s
//
// The delay starts at the backoff and doubles after each failed attempt, capped
// at 30s, so the defaults wait about 31s in total (1+2+4+8+16s between 6 tries).
//
// See NewPoolWithRetry for which failures are retried and why the DSN should
// set connect_timeout.
package pgxdb
