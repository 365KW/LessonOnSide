import { useI18n } from './i18n';
import { formatFileSize } from './format';

type FileKind = 'pdf' | 'image' | 'document' | 'archive' | 'other';

const KIND_BY_EXT: Record<string, FileKind> = {
  pdf: 'pdf',
  png: 'image', jpg: 'image', jpeg: 'image', gif: 'image', webp: 'image', svg: 'image', bmp: 'image',
  doc: 'document', docx: 'document', txt: 'document', md: 'document', rtf: 'document', odt: 'document', csv: 'document', xls: 'document', xlsx: 'document', ppt: 'document', pptx: 'document',
  zip: 'archive', rar: 'archive', '7z': 'archive', tar: 'archive', gz: 'archive'
};

const KIND_LABEL: Record<FileKind, string> = {
  pdf: 'ui.file.pdf',
  image: 'ui.file.image',
  document: 'ui.file.document',
  archive: 'ui.file.archive',
  other: 'ui.file.other'
};

function fileKind(name: string, mime?: string): FileKind {
  const ext = String(name || '').split('.').pop()?.toLowerCase() || '';
  if (KIND_BY_EXT[ext]) return KIND_BY_EXT[ext];
  if (mime && mime.startsWith('image/')) return 'image';
  if (mime === 'application/pdf') return 'pdf';
  if (mime && (mime.includes('zip') || mime.includes('compressed'))) return 'archive';
  if (mime && mime.startsWith('text/')) return 'document';
  return 'other';
}

function FileIcon({ kind }: { kind: FileKind }) {
  return (
    <svg className="attachment-icon" viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" />
      <path d="M14 3v5h5" />
      {kind === 'image' ? <><circle cx="10" cy="13" r="1.4" /><path d="m8 18 3-3 2 2 2-2 2 3" /></> : null}
      {kind === 'archive' ? <><path d="M10 12h4" /><path d="M10 15h4" /><path d="M12 3v3" /><path d="M10 6h4v2h-4z" /></> : null}
      {kind === 'pdf' ? <><path d="M9 16v-5h2a1.5 1.5 0 0 1 0 3H9" /><path d="M14 11v5" /></> : null}
      {kind === 'document' ? <><path d="M9 12h6" /><path d="M9 15h6" /><path d="M9 18h4" /></> : null}
    </svg>
  );
}

type Props = {
  name: string;
  size?: number | null;
  mime?: string;
  onClick?: () => void;
  compact?: boolean;
};

export default function AttachmentCard({ name, size, mime, onClick, compact }: Props) {
  const { t } = useI18n();
  const kind = fileKind(name, mime);
  const label = t(KIND_LABEL[kind]);
  const content = (
    <>
      <FileIcon kind={kind} />
      <span className="attachment-main">
        <span className="attachment-name">{name}</span>
        <span className="attachment-meta">
          {label}
          {typeof size === 'number' ? ` · ${formatFileSize(size)}` : ''}
        </span>
      </span>
    </>
  );
  if (!onClick) {
    return <span className={`attachment-card${compact ? ' compact' : ''}`}>{content}</span>;
  }
  return (
    <button type="button" className={`attachment-card${compact ? ' compact' : ''}`} onClick={onClick} aria-label={`${t('ui.common.download')} ${name}`} title={`${t('ui.common.download')} ${name}`}>
      {content}
    </button>
  );
}
