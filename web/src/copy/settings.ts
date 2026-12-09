// Workspace settings (Admin).
import { defineDashboardMessages } from '@appthrust/platform-dashboard-i18n'

export const settingsMessages = defineDashboardMessages({
  'skill-hub.settings.title': { defaultMessage: 'Workspace settings', translations: { ja: 'ワークスペースの設定' } },
  'skill-hub.settings.lead': { defaultMessage: 'Rules that apply to every skill and agent in this hub.', translations: { ja: 'このハブのすべてのスキルとエージェントに適用される決まりです。' } },
  'skill-hub.settings.adminOnly': { defaultMessage: 'Only administrators can change the workspace settings.', translations: { ja: 'ワークスペースの設定を変えられるのは管理者だけです。' } },
  'skill-hub.settings.name': { defaultMessage: 'Workspace name', translations: { ja: '名前' } },
  'skill-hub.settings.nameHint': { defaultMessage: 'Shown as the owner of the Claude Code marketplace.', translations: { ja: 'Claude Code のマーケットプレイスの提供者名として表示されます。' } },
  'skill-hub.settings.agentPublish': { defaultMessage: 'When an agent publishes a version', translations: { ja: 'エージェントが版を公開したとき' } },
  'skill-hub.settings.publish.review': { defaultMessage: 'A person reviews it first (recommended)', translations: { ja: '人がレビューしてから配信する (おすすめ)' } },
  'skill-hub.settings.publish.reviewBody': {
    defaultMessage: 'The version waits in the review queue. Agents receive it only after a person approves it.',
    translations: { ja: '版はレビュー待ちに入り、人が承認してはじめてエージェントに届きます。' },
  },
  'skill-hub.settings.publish.direct': { defaultMessage: 'Deliver at once', translations: { ja: 'すぐに配信する' } },
  'skill-hub.settings.publish.directBody': {
    defaultMessage: 'The version is approved in the name of the agent’s owner and reaches every agent immediately.',
    translations: { ja: 'エージェントの責任者の名前で承認され、すぐにすべてのエージェントに届きます。' },
  },
  'skill-hub.settings.publish.directWarn': {
    defaultMessage: 'Skills are instructions agents execute. Without review, one agent’s mistake or a prompt injection reaches every agent.',
    translations: { ja: 'スキルはエージェントが実行する指示です。レビューがないと、1 つのエージェントの誤りやプロンプトインジェクションが、すべてのエージェントに届きます。' },
  },
  'skill-hub.settings.feeds': { defaultMessage: 'Feeds (for clients that cannot sign in)', translations: { ja: 'フィード (サインインできないクライアント向け)' } },
  'skill-hub.settings.feedsOn': { defaultMessage: 'Allow feeds', translations: { ja: 'フィードを使える' } },
  'skill-hub.settings.feedsOnBody': {
    defaultMessage: 'People can create read-only, expiring feed URLs, for example for the skills CLI.',
    translations: { ja: '期限付きで読み取り専用のフィード URL を、人が作れます (skills CLI など)。' },
  },
  'skill-hub.settings.feedsOff': { defaultMessage: 'Turn feeds off', translations: { ja: 'フィードを無効にする' } },
  'skill-hub.settings.feedsOffBody': {
    defaultMessage: 'Every existing feed URL stops working at once and no new feed can be created.',
    translations: { ja: '既存のフィード URL はすべてすぐに使えなくなり、新しく作ることもできなくなります。' },
  },
  'skill-hub.settings.saved': { defaultMessage: 'Settings saved', translations: { ja: '設定を保存しました' } },
})
