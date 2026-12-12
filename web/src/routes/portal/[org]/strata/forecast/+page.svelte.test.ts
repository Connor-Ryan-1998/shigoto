import { beforeEach, describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import { setPage } from '../../../../../lib/test/app.svelte';
import { mockApi } from '../../../../../lib/test/mock-api';
import { forecastFixture } from '../../../../../lib/test/strataForecast';
import Page from './+page.svelte';

const base = '/api/v1/portal/acme/strata';

beforeEach(() => setPage({ params: { org: 'acme' }, url: new URL('http://localhost/portal/acme/strata/forecast') }));

describe('strata member forecast', () => {
	it('shows the forecast with a print link and no editing', async () => {
		mockApi({ [`GET ${base}`]: { name: 'Harbour View CTS', cts_number: '', compliance: { reports: [] } }, [`GET ${base}/forecast`]: forecastFixture });
		render(Page);
		expect(await screen.findByText('Cash flow chart')).toBeTruthy();
		expect(screen.getByRole('link', { name: 'Print report' }).getAttribute('href')).toBe('/portal/acme/strata/forecast/print');
		expect(screen.queryByRole('button', { name: /assumptions|levies|set up/i })).toBeNull();
	});

	it('says when no forecast has been prepared', async () => {
		mockApi({ [`GET ${base}`]: { name: 'S', cts_number: '', compliance: { reports: [] } }, [`GET ${base}/forecast`]: { settings: null, forecast: null, assets: [] } });
		render(Page);
		expect(await screen.findByText('No forecast has been prepared yet.')).toBeTruthy();
		expect(screen.queryByRole('link', { name: 'Print report' })).toBeNull();
		expect(screen.queryByRole('button')).toBeNull();
	});
});
