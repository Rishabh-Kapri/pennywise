// Its own module so that importing it lazily takes the toast queue and not the
// whole of HeroUI: `import('@heroui/react')` can't be tree-shaken.
export { toast as heroToast } from '@heroui/react';
