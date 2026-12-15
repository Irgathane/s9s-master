public class Dummy3 {
    public static void main(String[] args) {
        int counter = 0;
        while (true) {
            counter++;
            System.out.printf("[dummy3] DEBUG metric.value=%d ts=%s%n", counter * 42, java.time.Instant.now());
            System.err.printf("[dummy3] INFO  processed batch=%d ts=%s%n", counter, java.time.Instant.now());
            try { Thread.sleep(3000); } catch (InterruptedException e) { break; }
        }
    }
}