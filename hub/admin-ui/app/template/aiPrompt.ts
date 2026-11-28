// SPDX-License-Identifier: MIT
// The prompt the /templates builder hands to an AI: the rules, the live component reference, a worked example and,
// when there is one, the validation error to fix. Plain TypeScript so it needs no Nuxt auto-imports.
import { componentReference } from './template.ts'

export function aiPrompt(o: { template: string, data: string, error?: string, example: { template: string, data: string } }): string {
  const ref = componentReference().map(([n, p]) => '- ' + n + ': ' + p).join('\n')
  const cur = o.template.trim() === '' ? '' : '\n\nMy current template:\n```json\n' + o.template.trim() + '\n```'
  const err = o.error ? '\n\nThe hub rejects my current template with: ' + o.error + '\nFix that and keep everything else.' : ''
  return `You write Hansho templates: JSON that draws a notification, Live Activity or widget on an iPhone from the data of a message.

Reply with one JSON template only, no prose.

Rules
- The root is a vstack or hstack. Every node is {"type": ...}. Unknown properties are errors.
- Placeholders {{a.b.0.c}} read the message data (dot path, numeric array indexes); a missing value renders empty.
- "if": "path" or "!path" on any node drops it unless the value is truthy (falsy with !).
- foreach {"each": "path", "body": node} repeats body per array item; inside, {{item}}, {{item.field}}, {{index}}. No foreach inside foreach.
- Numbers may be a literal or {"bind": "path"}. Colors are {"light": "#RRGGBB", "dark": "#RRGGBB"}.
- Root only: tint and background (colors). Nested stacks may also have background.
- Limits: depth 8, 64 nodes, 512 characters per text, 16 placeholders per string.
- symbol.name is an SF Symbol. image.url is https or a pure {{path}}.

Components and their properties
${ref}

Example template
\`\`\`json
${o.example.template.trim()}
\`\`\`
Its data
\`\`\`json
${o.example.data.trim()}
\`\`\`${cur}

My message data:
\`\`\`json
${o.data.trim() || '{}'}
\`\`\`${err}

What I want: <describe the template here>
`
}
