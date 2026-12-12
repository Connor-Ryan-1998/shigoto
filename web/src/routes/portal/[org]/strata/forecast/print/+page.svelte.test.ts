import { beforeEach, describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import { setPage } from '../../../../../../lib/test/app.svelte';
import { mockApi } from '../../../../../../lib/test/mock-api';
import { forecastFixture } from '../../../../../../lib/test/strataForecast';
import Page from './+page.svelte';

const base = '/api/v1/portal/acme/strata';

beforeEach(() => setPage({ params: { org: 'acme' }, url: new URL('http://localhost/portal/acme/strata/forecast/print') }));

describe('strata member forecast report', () => {
	it('renders the printable report with a way back', async () => {
		mockApi({ [`GET ${base}`]: { name: 'Harbour View CTS', cts_number: '12345', compliance: { reports: [] } }, [`GET ${base}/forecast`]: forecastFixture });
		render(Page);
		expect(await screen.findByRole('heading', { name: 'Harbour View CTS sinking fund forecast' })).toBeTruthy();
		expect(screen.getByRole('link', { name: 'Back to forecast' }).getAttribute('href')).toBe('/portal/acme/strata/forecast');
		expect(screen.getByRole('button', { name: 'Print' })).toBeTruthy();
	});

	it('says when no forecast has been prepared', async () => {
		mockApi({ [`GET ${base}`]: { name: 'S', cts_number: '', compliance: { reports: [] } }, [`GET ${base}/forecast`]: { settings: null, forecast: null, assets: [] } });
		render(Page);
		expect(await screen.findByText('No forecast has been prepared yet.')).toBeTruthy();
	});
});
