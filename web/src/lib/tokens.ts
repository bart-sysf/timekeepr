import type { components } from '@/lib/api/schema'
import { call, type Outcome } from '@/lib/catalog'

type Schemas = components['schemas']
export type ApiToken = Schemas['ApiToken']
export type ApiTokenPreset = Schemas['ApiTokenPreset']
export type ApiTokenCreate = Schemas['ApiTokenCreate']
export type ApiTokenCreated = Schemas['ApiTokenCreated']

const base = (orgId: string) => `/organizations/${orgId}/api-tokens`

/** The signed-in user's own unrevoked tokens of the organization, newest first. */
export async function listTokens(orgId: string): Promise<Outcome<ApiToken[]>> {
  const result = await call<Schemas['ApiTokenList']>('GET', base(orgId))
  return result.ok ? { ok: true, data: result.data.items } : result
}

/** The answer holds the secret, which the server never shows again. */
export function createToken(orgId: string, body: ApiTokenCreate): Promise<Outcome<ApiTokenCreated>> {
  return call<ApiTokenCreated>('POST', base(orgId), { body })
}

export function revokeToken(orgId: string, id: string): Promise<Outcome<ApiToken>> {
  return call<ApiToken>('POST', `${base(orgId)}/${id}/revoke`)
}
