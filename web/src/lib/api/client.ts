import createClient, { type Middleware } from 'openapi-fetch'
import type { paths } from './schema'

export const api = createClient<paths>({ baseUrl: '/api/v1' })

let onUnauthorized: (() => void) | undefined

/** Registers what happens when a session ends in the middle of a visit. */
export function setUnauthorizedHandler(fn: (() => void) | undefined): void {
  onUnauthorized = fn
}

// The initial /me 401 and a failed login are normal answers that the router guard
// and the login form handle; any other 401 means the session ended.
export const unauthorizedMiddleware: Middleware = {
  onResponse({ response, schemaPath }) {
    if (response.status === 401 && schemaPath !== '/auth/login' && schemaPath !== '/me') onUnauthorized?.()
    return undefined
  },
}
api.use(unauthorizedMiddleware)
