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
    backgroundColor: [
      '#b6e3f4', '#c0aedc', '#d1d4f9', '#ffd5dc', '#ffdfbf',
      '#e7e5e4', '#f5f5f4', '#dcfce7', '#fef3c7', '#e0f2fe',
    ],
    backgroundColorFill: 'linear',
    backgroundColorAngle: [0, 330],
    baseColor: ['#f9c9b6'],
    hairVariant: ['fonze', 'full', 'pixie'],
    hairColor: [
      '#6bd9e9', '#77311d', '#9287ff', '#ac6651', '#000000', '#d2eff3',
      '#e0ddff', '#f4d150', '#f9c9b6', '#fc909f', '#ffeba4', '#ffedef',
    ],
    eyesVariant: ['eyes', 'eyesShadow', 'round', 'smiling', 'smilingShadow'],
    mouthVariant: ['smile', 'smirk', 'laughing'],
    facialHairProbability: 0,
  })

  return avatar.toDataUri()
}
