import { useSearchParams } from 'react-router-dom'
import AssetListPage from './AssetList'
import EnterpriseAssetsPage from './EnterpriseAssets'

/**
 * /assets is the enterprise hierarchy by default; `?view=flat` keeps the
 * classic flat table (search, add, batch delete) one click away.
 */
export default function AssetsPage() {
  const [sp] = useSearchParams()
  if (sp.get('view') === 'flat') return <AssetListPage />
  return <EnterpriseAssetsPage />
}
