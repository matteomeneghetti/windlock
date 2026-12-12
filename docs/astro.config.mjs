import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

export default defineConfig({
	site: 'https://matteomeneghetti.github.io',
	base: '/windlock',
	integrations: [
		starlight({
			title: 'windlock',
			description: 'Reproducible Zephyr RTOS builds from one lockfile.',
			social: [
				{
					icon: 'github',
					label: 'GitHub',
					href: 'https://github.com/matteomeneghetti/windlock',
				},
			],
			customCss: ['./src/styles/custom.css'],
			sidebar: [
				{ label: 'Getting Started', slug: 'getting-started' },
				{
					label: 'Guides',
					items: [
						{ label: 'Existing Projects & Targets', slug: 'guides/existing-projects' },
						{ label: 'Flashing & Debugging', slug: 'guides/flashing-and-debugging' },
						{ label: 'Editor Support (clangd)', slug: 'guides/editor-support' },
					],
				},
				{
					label: 'Reference',
					items: [
						{ label: 'Supported Hardware', slug: 'reference/supported-hardware' },
						{ label: 'CLI Commands', slug: 'reference/commands' },
						{ label: 'Files & Architecture', slug: 'reference/files-and-architecture' },
					],
				},
			],
		}),
	],
});
