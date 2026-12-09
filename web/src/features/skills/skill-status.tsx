// Status changes on the skill page: a reviewer deprecates (with a note that
// agents and people read) or reactivates; an Admin archives (hidden from
// agents, history kept) or brings an archived skill back.
import { Archive, ArchiveRestore, CircleOff, RotateCcw } from 'lucide-react'
import { useId, useState } from 'react'
import { useUpdateSkill } from '../../api/queries'
import type { Skill, SkillStatus } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { useSession } from '../../shell/use-session'
import { ActionError, Button, ConfirmDialog, Dialog, Field, showToast, TextArea } from '../../ui'

export function StatusActions({ skill }: { skill: Skill }) {
  const { t } = useText()
  const { canReview, isAdmin } = useSession()
  const update = useUpdateSkill(skill.name)
  const [open, setOpen] = useState<SkillStatus | null>(null)
  const [note, setNote] = useState('')
  const noteId = useId()
  const change = (status: SkillStatus) => {
    update.reset()
    setNote(skill.deprecationNote)
    setOpen(status)
  }
  const confirm = (status: SkillStatus) =>
    update.mutate(status === 'deprecated' ? { status, deprecationNote: note.trim() } : { status }, {
      onSuccess: () => {
        setOpen(null)
        showToast({ tone: 'success', title: t(`skill-hub.skill.changed.${status}`, { name: skill.name }) })
      },
    })
  const archived = skill.status === 'archived'
  return (
    <>
      {canReview && !archived ? (
        skill.status === 'deprecated' ? (
          <Button size="sm" icon={<RotateCcw />} onClick={() => change('active')}>
            {t('skill-hub.skill.reactivate')}
          </Button>
        ) : (
          <Button size="sm" icon={<CircleOff />} onClick={() => change('deprecated')}>
            {t('skill-hub.skill.deprecate')}
          </Button>
        )
      ) : null}
      {isAdmin ? (
        archived ? (
          <Button size="sm" icon={<ArchiveRestore />} onClick={() => change('active')}>
            {t('skill-hub.skill.unarchive')}
          </Button>
        ) : (
          <Button size="sm" tone="ghost" icon={<Archive />} onClick={() => change('archived')}>
            {t('skill-hub.skill.archive')}
          </Button>
        )
      ) : null}
      <Dialog
        open={open === 'deprecated'}
        onOpenChange={(next) => !next && !update.isPending && setOpen(null)}
        title={t('skill-hub.skill.deprecateTitle', { name: skill.name })}
        description={t('skill-hub.skill.deprecateBody')}
        footer={
          <>
            <Button onClick={() => setOpen(null)} disabled={update.isPending}>
              {t('skill-hub.common.cancel')}
            </Button>
            <Button tone="primary" loading={update.isPending} onClick={() => confirm('deprecated')}>
              {t('skill-hub.skill.deprecate')}
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          <Field id={noteId} label={t('skill-hub.skill.deprecationNote')} hint={t('skill-hub.skill.deprecationNoteHint')}>
            <TextArea id={noteId} value={note} onChange={(event) => setNote(event.target.value)} autoFocus />
          </Field>
          {update.error ? <ActionError error={update.error} /> : null}
        </div>
      </Dialog>
      <ConfirmDialog
        open={open === 'active' || open === 'archived'}
        onOpenChange={(next) => !next && setOpen(null)}
        title={t(open === 'archived' ? 'skill-hub.skill.archiveTitle' : archived ? 'skill-hub.skill.unarchiveTitle' : 'skill-hub.skill.reactivateTitle', { name: skill.name })}
        body={t(open === 'archived' ? 'skill-hub.skill.archiveBody' : archived ? 'skill-hub.skill.unarchiveBody' : 'skill-hub.skill.reactivateBody')}
        confirmLabel={t(open === 'archived' ? 'skill-hub.skill.archive' : archived ? 'skill-hub.skill.unarchive' : 'skill-hub.skill.reactivate')}
        tone={open === 'archived' ? 'danger' : 'primary'}
        pending={update.isPending}
        error={update.error}
        onConfirm={() => confirm(open === 'archived' ? 'archived' : 'active')}
      />
    </>
  )
}
