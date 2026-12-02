import { Avatar, Style } from '@dicebear/core'
import micahDefinition from '@dicebear/styles/micah.json'

const micah = new Style(micahDefinition)

/**
 * 基于种子生成一致的头像
 * @param seed 种子值（用户名、邮箱、ID等）
 * @returns Data URL 格式的 SVG 头像，可直接用于 img 标签的 src 属性
 */
export function generateAvatar(seed: string): string {
  if (!seed) {
    seed = Math.random().toString(36).substring(7)
  }

  const avatar = new Avatar(micah, {
    seed,
    flip: 'none',
    backgroundColor: ['#b6e3f4', '#c0aedc', '#d1d4f9', '#ffd5dc', '#ffdfbf'],
    backgroundColorFill: 'linear',
    backgroundColorAngle: [0, 330],
    baseColor: ['#ac6651', '#f9c9b6'],
    facialHairProbability: 0,
  })

  return avatar.toDataUri()
}
