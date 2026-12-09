// All Skill Hub wording, as dashboard-i18n catalogs: the English source is the
// `defaultMessage`, Japanese (the audience's default) is `translations.ja`.
// Screens read it through `useText().t(id, values)` (src/i18n.tsx); no screen
// hardcodes user-facing text.
import type { DashboardMessageCatalog } from '@appthrust/platform-dashboard-i18n'
import { commonMessages } from './common'
import { connectMessages } from './connect'
import { peopleMessages } from './people'
import { reviewMessages } from './review'
import { settingsMessages } from './settings'
import { skillMessages } from './skills'

export const catalogs: readonly DashboardMessageCatalog[] = [commonMessages, skillMessages, reviewMessages, peopleMessages, connectMessages, settingsMessages]

export type MessageId =
  | keyof typeof commonMessages
  | keyof typeof skillMessages
  | keyof typeof reviewMessages
  | keyof typeof peopleMessages
  | keyof typeof connectMessages
  | keyof typeof settingsMessages
