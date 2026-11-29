// The JSON admin API of docs/admin-nuxt.md section 2, as TypeScript types. This is the only place the wire shapes live.
// Go writes golden responses (hub/internal/api/testdata/admin/*.json); test/contract/*.ts types them against this file.
// Times are RFC 3339 UTC strings. Absent optional values are null, never omitted.

export type Time = string
export type Level = 'passive' | 'active' | 'time-sensitive' | 'critical' | 'page'
export type Audience = { mode: 'everyone' | 'only' | 'except'; users: string[]; groups: string[] }

// 2.1 errors
export type ErrorCode =
  | 'invalid_request' | 'invalid_template' | 'invalid_json' | 'signed_out' | 'wrong_password' | 'bad_origin' | 'bad_csrf'
  | 'not_found' | 'method_not_allowed' | 'exists' | 'in_use' | 'version_conflict' | 'managed' | 'already_revoked'
  | 'not_allowed' | 'too_large' | 'unsupported_media_type' | 'locked' | 'internal'
export interface ApiErrorBody {
  error: ErrorCode
  message: string
  fields?: Record<string, string>
  used_by?: Use[]
  version?: number
  managed_by?: string
  revoked_at?: Time
  retry_after?: number
}

// 2.2 session
export interface Session { hub: { display_name: string }; csrf: string; expires_at: Time }
export interface LoginRequest { password: string }

// 2.3 people and pairing
export interface Device { name: string; platform: string; joined_at: Time }
export interface Person { name: string; display_name: string; paired_at: Time; devices: Device[] }
export interface PeopleResponse { display_name_edit: boolean; people: Person[] }
export interface DisplayNameRequest { person: string; display_name: string }
export interface RemovePersonRequest { person: string }
export interface RemovePersonResponse { removed: number }
export interface PairRequest { name: string }
export interface PairResponse { name: string; link: string; expires_at: Time; qr: { size: number; path: string } | null }

// 2.4 API keys
export interface ApiKey { id: number; name: string; created_at: Time; revoked_at: Time | null }
export interface KeysResponse { keys: ApiKey[] }
export interface CreateKeyRequest { name: string }
export interface CreateKeyResponse { key: ApiKey; secret: string }

// 2.5 channels
export interface ChannelAction { id: string; title: string; kind?: string; url?: string; ack?: boolean; [other: string]: unknown }
export interface Channel {
  id: string; name: string; default_level: Level; max_level: Level; sound: string; template_id: string; thread: string
  actions: ChannelAction[]; audience: Audience; managed_by: string
}
export type ChannelInput = Omit<Channel, 'id' | 'managed_by'>
export interface ChannelCreate extends ChannelInput { id: string }
export interface ChannelsResponse { channels: Channel[] }

// 2.6 groups
export interface GroupUse { id: string; name: string; mode: Audience['mode'] }
export interface Group { id: string; members: string[]; managed_by: string; used_by: GroupUse[] }
export interface GroupsResponse { groups: Group[] }
export interface GroupCreate { id: string; members: string[] }
export interface GroupInput { members: string[] }

// 2.7 templates (the body is the template JSON; its shape belongs to the renderer, app/template/)
export type Use = { kind: 'channel'; id: string; name: string } | { kind: 'feed'; id: string; external_user_id: string; name: string }
export interface TemplateItem { id: string; version: number; nodes: number; used_by: Use[]; managed_by: string }
export interface Template extends TemplateItem { body: Record<string, unknown> }
export interface TemplatesResponse { templates: TemplateItem[] }
export interface TemplateCreate { id: string; body: Record<string, unknown> }
export interface TemplateUpdate { base_version: number; body: Record<string, unknown> }
export interface TemplateSaved extends Template { changed: boolean }

// 2.8 feeds (the data is never returned)
// null in an override means "not overridden, the published value applies"; "" is a real override (2.8).
// A feed nobody overrode has override: null as a whole.
export interface FeedOverride { title: string | null; template_id: string | null; audience: Audience | null }
export interface Feed {
  id: string; external_user_id: string; channel: string; updated_at: Time
  published: { title: string; template_id: string; audience: Audience | null }
  override: FeedOverride | null
  effective: { title: string; template_id: string; audience: Audience; audience_from: 'admin' | 'feed' | 'channel' | 'everyone' | 'person' }
}
export interface FeedsResponse { feeds: Feed[] }
export type FeedOverrideRequest = FeedOverride

// 2.9 sounds
export interface Sound { id: string; content_type: string; size: number; sha256_prefix: string; used_by: Use[]; managed_by: string }
export interface SoundsResponse { sounds: Sound[] }

// 2.10 test messages and status
export interface SendOptions { person: string; devices: number; channels: { id: string; name: string; default_level: Level; max_level: Level }[] }
export interface SendRequest {
  person: string; channel: string; level: string | null; title: string; body: string
  data: Record<string, unknown> | null; page: { interval_s: number | null; max_retries: number | null }
}
export interface MessageDelivery { device_id: string; status: string; error: string | null }
export interface Message {
  id: string; person: string; channel: string; level: string; status: string; attempts: number
  created_at: Time; acked_at: Time | null; acked_by: string | null; deliveries: MessageDelivery[]
}
export interface SendResponse { message: Message; lowered_from: 'page' | null }

// 2.11 settings
export interface SettingsResponse { settings: { name: string; value: string; env: string[]; note: string }[]; logo: boolean }
