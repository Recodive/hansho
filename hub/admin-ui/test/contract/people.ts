// Types the people-side Go goldens (hub/internal/api/testdata/admin/people-*.json) against app/api/contract.ts.
import type {
  ApiKey, CreateKeyRequest, CreateKeyResponse, DisplayNameRequest, KeysResponse, Message, PairRequest, PairResponse, PeopleResponse,
  Person, RemovePersonRequest, RemovePersonResponse, SendOptions, SendRequest, SendResponse, SettingsResponse,
} from '../../app/api/contract'
import { golden } from './foundation'
import list from '../../../internal/api/testdata/admin/people-list.json'
import displayName from '../../../internal/api/testdata/admin/people-display-name.json'
import pair from '../../../internal/api/testdata/admin/people-pair.json'
import keys from '../../../internal/api/testdata/admin/people-keys.json'
import keyCreated from '../../../internal/api/testdata/admin/people-key-created.json'
import options from '../../../internal/api/testdata/admin/people-send-options.json'
import sent from '../../../internal/api/testdata/admin/people-send.json'
import message from '../../../internal/api/testdata/admin/people-message.json'
import settings from '../../../internal/api/testdata/admin/people-settings.json'

golden<PeopleResponse>()(list)
golden<Person>()(displayName)
golden<PairResponse>()(pair)
golden<KeysResponse>()(keys)
golden<ApiKey>()(keys.keys[0]!)
golden<CreateKeyResponse>()(keyCreated)
golden<SendOptions>()(options)
golden<SendResponse>()(sent)
golden<Message>()(message)
golden<SettingsResponse>()(settings)

// The request bodies the people pages send.
export const requests = {
  displayName: { person: 'alex', display_name: 'Alex K' } satisfies DisplayNameRequest,
  remove: { person: 'alex' } satisfies RemovePersonRequest,
  removed: { removed: 2 } satisfies RemovePersonResponse,
  pair: { name: 'alex' } satisfies PairRequest,
  key: { name: 'ci' } satisfies CreateKeyRequest,
  send: {
    person: 'alex', channel: 'alerts', level: null, title: 'T', body: 'B', data: null, page: { interval_s: null, max_retries: null },
  } satisfies SendRequest,
}
