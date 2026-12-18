package app.levidpi

import android.content.Context
import android.net.Uri
import android.os.ParcelFileDescriptor
import java.io.Closeable
import java.io.File
import java.io.FileInputStream
import java.io.IOException
import java.io.InputStream
import java.io.RandomAccessFile
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.nio.channels.FileChannel
import java.util.zip.Inflater
import java.util.zip.InflaterInputStream

/**
 * Küçük bir zip okuyucu: girdileri dosyanın sonundaki dizinden bulur.
 *
 * Hazır ZipInputStream burada işe yaramıyor: .xapk dosyaları girdileri
 * sıkıştırmadan ve boyutlarını başa yazmadan saklıyor, böyle bir zip baştan
 * sona sırayla okunamıyor. ZipFile ise dosya yolu istiyor; elimizde yalnızca
 * dosya seçicinin verdiği bir tanıtıcı var.
 */
class ZipArchive private constructor(
    private val channel: FileChannel,
    private val owners: List<Closeable>,
    private val temp: File?,
) : Closeable {

    class Entry(
        val name: String,
        val method: Int,
        val compressedSize: Long,
        val size: Long,
        internal val headerOffset: Long,
    )

    val entries: List<Entry> = readDirectory()

    /** Girdinin açılmış içeriğini okur. */
    fun open(entry: Entry): InputStream {
        val header = read(entry.headerOffset, 30)
        if (header.getInt(0) != LOCAL_HEADER) throw IOException("yerel başlık yok")
        val start = entry.headerOffset + 30 + u16(header, 26) + u16(header, 28)
        return when (entry.method) {
            STORED -> Range(start, entry.compressedSize, pad = false)
            // Başlıksız akışın sonunda Inflater fazladan bir bayt bekleyebilir.
            DEFLATED -> InflaterInputStream(Range(start, entry.compressedSize, pad = true), Inflater(true), 64 * 1024)
            else -> throw IOException("desteklenmeyen sıkıştırma: ${entry.method}")
        }
    }

    override fun close() {
        try {
            channel.close()
        } catch (e: IOException) {
            // Kapatırken yapılacak bir şey yok.
        }
        for (owner in owners) {
            try {
                owner.close()
            } catch (e: IOException) {
                // aynı
            }
        }
        temp?.delete()
    }

    private fun readDirectory(): List<Entry> {
        val fileSize = channel.size()
        // Dizinin sonu kaydı dosyanın son 64 KB'sinde bir yerdedir.
        val tailSize = minOf(fileSize, 65557L).toInt()
        if (tailSize < 22) throw IOException("zip değil")
        val tail = read(fileSize - tailSize, tailSize)
        var at = tailSize - 22
        while (at >= 0 && tail.getInt(at) != END_OF_DIRECTORY) at--
        if (at < 0) throw IOException("zip değil")

        val count = u16(tail, at + 10)
        val size = u32(tail, at + 12)
        val offset = u32(tail, at + 16)
        if (count == 0xffff || offset == 0xffffffffL || size > 64L * 1024 * 1024) {
            throw IOException("zip64 desteklenmiyor")
        }

        val directory = read(offset, size.toInt())
        val out = ArrayList<Entry>(count)
        var p = 0
        repeat(count) {
            if (p + 46 > directory.limit() || directory.getInt(p) != DIRECTORY_ENTRY) {
                throw IOException("zip dizini bozuk")
            }
            val nameLength = u16(directory, p + 28)
            val name = String(directory.array(), p + 46, nameLength, Charsets.UTF_8)
            out.add(
                Entry(
                    name = name,
                    method = u16(directory, p + 10),
                    compressedSize = u32(directory, p + 20),
                    size = u32(directory, p + 24),
                    headerOffset = u32(directory, p + 42),
                )
            )
            p += 46 + nameLength + u16(directory, p + 30) + u16(directory, p + 32)
        }
        return out
    }

    private fun read(position: Long, length: Int): ByteBuffer {
        val buffer = ByteBuffer.allocate(length).order(ByteOrder.LITTLE_ENDIAN)
        var at = position
        while (buffer.hasRemaining()) {
            val n = channel.read(buffer, at)
            if (n < 0) throw IOException("dosya beklenenden kısa")
            at += n
        }
        buffer.flip()
        return buffer
    }

    private fun u16(b: ByteBuffer, at: Int): Int = b.getShort(at).toInt() and 0xffff
    private fun u32(b: ByteBuffer, at: Int): Long = b.getInt(at).toLong() and 0xffffffffL

    /** Dosyanın bir aralığını akış olarak verir. */
    private inner class Range(private var position: Long, private var remaining: Long, private var pad: Boolean) :
        InputStream() {

        override fun read(): Int {
            val one = ByteArray(1)
            return if (read(one, 0, 1) < 0) -1 else one[0].toInt() and 0xff
        }

        override fun read(b: ByteArray, off: Int, len: Int): Int {
            if (len == 0) return 0
            if (remaining <= 0) {
                if (!pad) return -1
                pad = false
                b[off] = 0
                return 1
            }
            val want = minOf(len.toLong(), remaining).toInt()
            val n = channel.read(ByteBuffer.wrap(b, off, want), position)
            if (n < 0) throw IOException("dosya beklenenden kısa")
            position += n
            remaining -= n
            return n
        }
    }

    companion object {
        const val STORED = 0
        const val DEFLATED = 8
        private const val LOCAL_HEADER = 0x04034b50
        private const val DIRECTORY_ENTRY = 0x02014b50
        private const val END_OF_DIRECTORY = 0x06054b50

        /**
         * Seçilen dosyayı açar. Dosya yerel depodaysa doğrudan okunur; içinde
         * gezilemeyen bir kaynaktan (ör. bulut) geliyorsa önce [tempDir]'e
         * kopyalanır.
         */
        fun open(context: Context, uri: Uri, tempDir: File): ZipArchive {
            val descriptor: ParcelFileDescriptor? = try {
                context.contentResolver.openFileDescriptor(uri, "r")
            } catch (e: Exception) {
                null
            }
            if (descriptor != null) {
                val stream = FileInputStream(descriptor.fileDescriptor)
                val seekable = try {
                    stream.channel.position(0)
                    stream.channel.size() > 0
                } catch (e: IOException) {
                    false
                }
                if (seekable) {
                    return try {
                        ZipArchive(stream.channel, listOf(stream, descriptor), null)
                    } catch (e: Exception) {
                        stream.close()
                        descriptor.close()
                        throw e
                    }
                }
                stream.close()
                descriptor.close()
            }

            val copy = File(tempDir, "paket.zip")
            val input = context.contentResolver.openInputStream(uri) ?: throw IOException("dosya açılamadı")
            input.use { source -> copy.outputStream().use { source.copyTo(it, 256 * 1024) } }
            val file = RandomAccessFile(copy, "r")
            return try {
                ZipArchive(file.channel, listOf(file), copy)
            } catch (e: Exception) {
                file.close()
                copy.delete()
                throw e
            }
        }
    }
}
