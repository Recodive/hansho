// Types the Go golden responses of section 2.7 against app/api/contract.ts (see foundation.ts for how).
import type { ApiErrorBody, Template, TemplateCreate, TemplateItem, TemplateSaved, TemplateUpdate, TemplatesResponse } from '../../app/api/contract'
import { golden } from './foundation'
import list from '../../../internal/api/testdata/admin/catalog-templates-list.json'
import create from '../../../internal/api/testdata/admin/catalog-templates-create.json'
import put from '../../../internal/api/testdata/admin/catalog-templates-put.json'
import unchanged from '../../../internal/api/testdata/admin/catalog-templates-put-unchanged.json'
import conflict from '../../../internal/api/testdata/admin/catalog-templates-put-conflict.json'
import putInvalid from '../../../internal/api/testdata/admin/catalog-templates-put-invalid.json'
import createInvalid from '../../../internal/api/testdata/admin/catalog-templates-create-invalid.json'
import inUse from '../../../internal/api/testdata/admin/catalog-templates-delete-in-use-published.json'

golden<TemplatesResponse>()(list)
golden<Template>()(create)
golden<TemplateSaved>()(put)
golden<TemplateSaved>()(unchanged)
golden<ApiErrorBody>()(conflict)
golden<ApiErrorBody>()(putInvalid)
golden<ApiErrorBody>()(createInvalid)
golden<ApiErrorBody>()(inUse)

// The request bodies the editor sends.
export const created = { id: 'status', body: { type: 'vstack', children: [] } } satisfies TemplateCreate
export const updated = { base_version: 1, body: { type: 'vstack', children: [] } } satisfies TemplateUpdate
export type { TemplateItem }
