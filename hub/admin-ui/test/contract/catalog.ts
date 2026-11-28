// Types the catalog goldens (hub/internal/api/testdata/admin/catalog-*.json, except templates: WP8) against app/api/contract.ts.
import type { ApiErrorBody, Channel, ChannelAction, ChannelCreate, ChannelInput, Feed, FeedsResponse, Group, GroupCreate, GroupInput, Sound, SoundsResponse } from '../../app/api/contract'
import { golden } from './foundation'
import channelsList from '../../../internal/api/testdata/admin/catalog-channels-list.json'
import channelsCreate from '../../../internal/api/testdata/admin/catalog-channels-create.json'
import channelsCreateAction from '../../../internal/api/testdata/admin/catalog-channels-create-action.json'
import channelsPut from '../../../internal/api/testdata/admin/catalog-channels-put.json'
import channelsInvalid from '../../../internal/api/testdata/admin/catalog-channels-create-invalid.json'
import groupsGet from '../../../internal/api/testdata/admin/catalog-groups-get.json'
import groupsCreate from '../../../internal/api/testdata/admin/catalog-groups-create.json'
import groupsManaged from '../../../internal/api/testdata/admin/catalog-groups-managed.json'
import groupsTakeOver from '../../../internal/api/testdata/admin/catalog-groups-take-over.json'
import groupsInvalid from '../../../internal/api/testdata/admin/catalog-groups-create-invalid.json'
import groupsPutManaged from '../../../internal/api/testdata/admin/catalog-groups-put-managed.json'
import soundsList from '../../../internal/api/testdata/admin/catalog-sounds-list.json'
import soundsCreate from '../../../internal/api/testdata/admin/catalog-sounds-create.json'
import soundsInvalid from '../../../internal/api/testdata/admin/catalog-sounds-invalid.json'
import soundsInUse from '../../../internal/api/testdata/admin/catalog-sounds-delete-in-use.json'
import feedsList from '../../../internal/api/testdata/admin/catalog-feeds-list.json'
import feedsRepublished from '../../../internal/api/testdata/admin/catalog-feeds-get-republished.json'
import feedsPersonal from '../../../internal/api/testdata/admin/catalog-feeds-get-personal.json'
import feedsOverride from '../../../internal/api/testdata/admin/catalog-feeds-override.json'
import feedsPartial from '../../../internal/api/testdata/admin/catalog-feeds-override-partial.json'
import feedsReset from '../../../internal/api/testdata/admin/catalog-feeds-override-reset.json'
import feedsMissing from '../../../internal/api/testdata/admin/catalog-feeds-override-missing-keys.json'
import feedsPersonalErr from '../../../internal/api/testdata/admin/catalog-feeds-override-personal.json'
import groupsTrimmed from '../../../internal/api/testdata/admin/catalog-groups-create-trimmed.json'
import soundsReplace from '../../../internal/api/testdata/admin/catalog-sounds-replace.json'
import feedsInvalid from '../../../internal/api/testdata/admin/catalog-feeds-override-invalid.json'

// A sender may store an action without some keys (the golden does), and the hub passes the stored array through unchanged.
type StoredChannel = Omit<Channel, 'actions'> & { actions: Partial<ChannelAction>[] }

golden<{ channels: StoredChannel[] }>()(channelsList)
golden<StoredChannel>()(channelsCreate)
golden<ApiErrorBody>()(channelsCreateAction)
golden<StoredChannel>()(channelsPut)
golden<ApiErrorBody>()(channelsInvalid)
golden<Group>()(groupsGet)
golden<Group>()(groupsCreate)
golden<Group>()(groupsTakeOver)
golden<Group>()(groupsManaged)
golden<ApiErrorBody>()(groupsInvalid)
golden<ApiErrorBody>()(groupsPutManaged)
golden<SoundsResponse>()(soundsList)
golden<Sound>()(soundsCreate)
golden<ApiErrorBody>()(soundsInvalid)
golden<ApiErrorBody>()(soundsInUse)
golden<FeedsResponse>()(feedsList)
golden<Feed>()(feedsRepublished)
golden<Feed>()(feedsPersonal)
golden<Feed>()(feedsOverride)
golden<Feed>()(feedsPartial)
golden<Feed>()(feedsReset)
golden<ApiErrorBody>()(feedsInvalid)
golden<Group>()(groupsTrimmed)
golden<Sound>()(soundsReplace)
golden<ApiErrorBody>()(feedsMissing)
golden<ApiErrorBody>()(feedsPersonalErr)

// The request bodies the pages send (the pages build them inline, so a renamed field is caught here and by the page tests).
export const channelPut = { name: 'A', default_level: 'active', max_level: 'critical', sound: '', template_id: '', thread: '', actions: [], audience: { mode: 'everyone', users: [], groups: [] } } satisfies ChannelInput
export const channelPost = { id: 'a', ...channelPut } satisfies ChannelCreate
export const groupPut = { members: [] } satisfies GroupInput
export const groupPost = { id: 'a', members: [] } satisfies GroupCreate
