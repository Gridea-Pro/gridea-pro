export type SaveMode = 'save' | 'draft' | 'publish'

interface Snapshot {
    fileName: string
    deleteFileName: string
    published: boolean
}

// 只合并尚未发送的请求。排队期间继续输入的内容不能混入已确认的发布快照。
export function createSaveQueue<T extends Snapshot, R>(
    write: (data: T) => Promise<R>,
    saved: (data: T, result: R, mode: SaveMode, version: number, last: boolean) => void,
    failed: (error: unknown) => void,
) {
    type Request = { data: T; mode: SaveMode; version: number }
    let current: Request | undefined
    let pending: Request | undefined
    let stopped = false

    async function drain(request: Request): Promise<void> {
        current = request
        try {
            const { data, mode, version } = request
            const result = await write(data)
            if (stopped) return
            const next = pending
            pending = undefined
            saved(data, result, mode, version, !next)
            if (next) {
                // 首次保存或上一次改名成功后，下一次改名的来源才确定。
                next.data.deleteFileName = next.data.fileName === data.fileName ? '' : data.fileName
                if (next.mode === 'save') next.data.published = data.published
                return drain(next)
            }
        } catch (error) {
            pending = undefined
            if (!stopped) failed(error)
        }
        current = undefined
    }

    return {
        enqueue(data: T, mode: SaveMode, version: number) {
            if (stopped) return
            if (!current) return drain({ data, mode, version })
            const latest = pending ?? current
            if (latest.version === version && (mode === latest.mode || mode === 'save')) return
            // 已明确选择发布或存草稿时，后续快捷保存只能更新正文，不能撤销该选择。
            if (mode === 'save' && pending) {
                mode = pending.mode
                data.published = pending.data.published
            }
            pending = { data, mode, version }
        },
        stop() {
            stopped = true
            pending = undefined
        },
    }
}
