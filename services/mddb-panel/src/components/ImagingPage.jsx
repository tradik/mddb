import ImagingStudies from './ImagingStudies';

/** The Imaging page (module `dicom`, off by default). */
export default function ImagingPage() {
  return (
    <div className="h-full overflow-y-auto bg-surface-muted p-4 sm:p-6">
      <h2 className="text-xl font-bold text-fg">Imaging</h2>
      <ImagingStudies />
    </div>
  );
}
