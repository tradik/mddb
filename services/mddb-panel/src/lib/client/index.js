/**
 * The client methods added in 2.19.0, grouped one module per feature and
 * mixed into the MDDB client's prototype at the end of mddb-client.js. Each
 * method uses the client's own `request`/`postForm`, so authentication and
 * error handling stay in one place.
 */
import { memoryMethods } from './memory';
import { schemaMethods } from './schemas';
import { bulkIngestMethods } from './bulk-ingest';
import { apiKeyMethods } from './api-keys';
import { aggregateMethods } from './aggregate';
import { duplicateMethods } from './duplicates';
import { batchMethods } from './batch';
import { importMethods } from './imports';
import { maintenanceMethods } from './maintenance';
import { featureMethods } from './features'; // GO-049
import { tenantMethods } from './tenants'; // GO-054
import { replicationMethods } from './replication'; // GO-051
import { placementMethods } from './placement'; // GO-052
import { trainingMethods } from './training';
import { dicomMethods } from './dicom';
import { dicomMaskMethods } from './dicom-masks';
import { dicomAttachmentMethods } from './dicom-attachments';
import { dicomDescribeMethods } from './dicom-describe';
import { dicomExplainMethods } from './dicom-explain';
import { dicomHistoryMethods } from './dicom-history';
import { dicomReportMethods } from './dicom-report';
import { dicomSegmenterMethods } from './dicom-segmenter';
import { dicomSystemMethods } from './dicom-systems';
import { dicomImportMethods } from './dicom-import';
import { dicomRegionMethods } from './dicom-region';
import { collectionAccessMethods } from './collection-access';

export const adminMethods = {
  ...memoryMethods,
  ...schemaMethods,
  ...bulkIngestMethods,
  ...apiKeyMethods,
  ...aggregateMethods,
  ...duplicateMethods,
  ...batchMethods,
  ...importMethods,
  ...maintenanceMethods,
  ...featureMethods,
  ...tenantMethods,
  ...replicationMethods,
  ...placementMethods,
  ...trainingMethods,
  ...dicomMethods,
  ...dicomMaskMethods,
  ...dicomAttachmentMethods,
  ...dicomDescribeMethods,
  ...dicomExplainMethods,
  ...dicomHistoryMethods,
  ...dicomReportMethods,
  ...dicomSegmenterMethods,
  ...dicomSystemMethods,
  ...dicomImportMethods,
  ...dicomRegionMethods,
  ...collectionAccessMethods,
};
