// Types the Go golden responses (hub/internal/api/testdata/admin/*.json) against app/api/contract.ts.
// A JSON import widens every string, so the literal unions of contract.ts (ErrorCode, Level, Audience.mode ...) are compared as
// plain strings: a renamed, removed or retyped field fails, a changed value does not (Go tests own the values).
// Later WPs import `golden` from here.
import type { ApiErrorBody, LoginRequest, Session } from '../../app/api/contract'
import sessionOk from '../../../internal/api/testdata/admin/session-ok.json'
import loginOk from '../../../internal/api/testdata/admin/session-login-ok.json'
import signedOut from '../../../internal/api/testdata/admin/session-signed-out.json'
import wrongPassword from '../../../internal/api/testdata/admin/session-login-wrong-password.json'
import locked from '../../../internal/api/testdata/admin/session-login-locked.json'

export type Wide<T> = T extends string ? string : T extends (infer U)[] ? Wide<U>[] : T extends object ? { [K in keyof T]: Wide<T[K]> } : T

/** golden<Type>()(json): json must have every field of Type, with its type, and no top-level field Type lacks. */
export const golden = <T>() => <G extends Wide<T>>(json: G & { [K in Exclude<keyof G, keyof T>]?: never }) => json

golden<Session>()(sessionOk)
golden<Session>()(loginOk)
golden<ApiErrorBody>()(signedOut)
golden<ApiErrorBody>()(wrongPassword)
golden<ApiErrorBody>()(locked)

// The one request body the foundation sends.
export const login = { password: 'correct-horse-battery' } satisfies LoginRequest
