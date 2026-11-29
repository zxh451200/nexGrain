import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/framework/ui/tabs'
import { DocsTab } from './DocsTab'
import { WfDefsTab } from './WfDefsTab'
import { WfInstsTab } from './WfInstsTab'

export default function WorkflowPage() {
  const { t } = useTranslation()
  const [tab, setTab] = useState('todo')

  return (
    <PageContainer>
      <PageHeader title={t('workflow.menu')} description={t('workflow.description')} />
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="todo">{t('workflow.tab.todo')}</TabsTrigger>
          <TabsTrigger value="done">{t('workflow.tab.done')}</TabsTrigger>
          <TabsTrigger value="defs">{t('workflow.tab.defs')}</TabsTrigger>
          <TabsTrigger value="docs">{t('workflow.tab.docs')}</TabsTrigger>
        </TabsList>
        <TabsContent value="todo">
          <WfInstsTab mode="todo" />
        </TabsContent>
        <TabsContent value="done">
          <WfInstsTab mode="done" />
        </TabsContent>
        <TabsContent value="defs">
          <WfDefsTab />
        </TabsContent>
        <TabsContent value="docs">
          <DocsTab />
        </TabsContent>
      </Tabs>
    </PageContainer>
  )
}
