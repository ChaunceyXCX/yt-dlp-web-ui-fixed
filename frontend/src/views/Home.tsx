import QuickDownload from '../console/QuickDownload'
import StatsBar from '../console/StatsBar'
import TaskBoard from '../console/TaskBoard'

export default function Home() {
  return (
    <div className="animate-rise mx-auto max-w-[1440px] space-y-4 px-5 py-6">
      <StatsBar />
      <QuickDownload />
      <TaskBoard />
    </div>
  )
}
