<script lang="ts">
  // Small inline SVG icon set (stroke icons, 24x24 viewBox).
  type IconName =
    | 'menu'
    | 'all'
    | 'star'
    | 'starFilled'
    | 'sparkle'
    | 'folder'
    | 'folderOpen'
    | 'inbox'
    | 'plus'
    | 'settings'
    | 'users'
    | 'chevronRight'
    | 'chevronDown'
    | 'chevronLeft'
    | 'collapse'
    | 'expand'
    | 'external'
    | 'check'
    | 'checkAll'
    | 'close'
    | 'edit'
    | 'trash'
    | 'up'
    | 'down'
    | 'grip'
    | 'refresh'
    | 'feed'
    | 'warning'
    | 'circle'
    | 'circleFilled';

  let { name, size = 18, label }: { name: IconName; size?: number; label?: string } = $props();

  const paths: Record<IconName, string> = {
    menu: 'M4 6h16M4 12h16M4 18h16',
    all: 'M4 5h16M4 10h16M4 15h10M4 20h10',
    star: 'M12 3l2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1L3.2 9.5l6.1-.9z',
    starFilled: 'M12 3l2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1L3.2 9.5l6.1-.9z',
    sparkle: 'M12 3v4M12 17v4M3 12h4M17 12h4M6 6l2.5 2.5M15.5 15.5L18 18M6 18l2.5-2.5M15.5 8.5L18 6',
    folder: 'M3 6a1 1 0 0 1 1-1h5l2 2h9a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1z',
    folderOpen: 'M3 6a1 1 0 0 1 1-1h5l2 2h8a1 1 0 0 1 1 1v2H6l-3 8zM6 10h15l-3 9H3',
    inbox: 'M3 13l3-8h12l3 8v6H3zM3 13h5l1 2h6l1-2h5',
    plus: 'M12 5v14M5 12h14',
    settings:
      'M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM19.4 15a1.6 1.6 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.6 1.6 0 0 0-2.7 1.2V21a2 2 0 1 1-4 0v-.1a1.6 1.6 0 0 0-2.7-1.2l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1A1.6 1.6 0 0 0 3.5 14H3a2 2 0 1 1 0-4h.1a1.6 1.6 0 0 0 1.2-2.7l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1A1.6 1.6 0 0 0 10 3.5V3a2 2 0 1 1 4 0v.1a1.6 1.6 0 0 0 2.7 1.2l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.6 1.6 0 0 0 1.2 2.7h.3a2 2 0 1 1 0 4h-.1a1.6 1.6 0 0 0-1.5 1.2z',
    users: 'M16 20v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M9 10a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM22 20v-2a4 4 0 0 0-3-3.9M16 2.1a4 4 0 0 1 0 7.8',
    chevronRight: 'M9 6l6 6-6 6',
    chevronDown: 'M6 9l6 6 6-6',
    chevronLeft: 'M15 6l-6 6 6 6',
    collapse: 'M11 7l-5 5 5 5M18 7l-5 5 5 5',
    expand: 'M13 7l5 5-5 5M6 7l5 5-5 5',
    external: 'M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5',
    check: 'M5 12l5 5 9-10',
    checkAll: 'M2 12l5 5 9-10M10 16l1 1 9-10',
    close: 'M6 6l12 12M18 6L6 18',
    edit: 'M4 20h4L19 9l-4-4L4 16zM14 6l4 4',
    trash: 'M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3',
    up: 'M12 19V5M6 11l6-6 6 6',
    down: 'M12 5v14M6 13l6 6 6-6',
    grip: 'M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01',
    refresh: 'M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7',
    feed: 'M5 19a1 1 0 1 0 0-.01M4 11a9 9 0 0 1 9 9M4 4a16 16 0 0 1 16 16',
    warning: 'M12 3l10 18H2zM12 10v5M12 18h.01',
    circle: 'M12 7a5 5 0 1 0 0 10 5 5 0 0 0 0-10z',
    circleFilled: 'M12 7a5 5 0 1 0 0 10 5 5 0 0 0 0-10z',
  };

  const filled = $derived(name === 'starFilled' || name === 'circleFilled');
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill={filled ? 'currentColor' : 'none'}
  stroke="currentColor"
  stroke-width={name === 'grip' ? 3 : 1.8}
  stroke-linecap="round"
  stroke-linejoin="round"
  role={label ? 'img' : undefined}
  aria-label={label}
  aria-hidden={label ? undefined : 'true'}
  focusable="false"
>
  <path d={paths[name]} />
</svg>
